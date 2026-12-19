package host

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/service"
	"github.com/Herrscherd/herrscher/core/vault"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	nsEnv          = "env"
	paramReason    = "reason"
	keyParam       = "Key"
	reasonParam    = "Reason"
	requestParam   = "Request"
	envFileVar     = "HERRSCHER_ENV_FILE"
	envFileMode    = 0o600
	hiddenEnvValue = "(set, hidden)"
	quotedMinimum  = 2
	envQuotable    = " \t#\"'$`\\"
	envLineFraming = 3
)

// EnvFileLineMax is the longest line, in bytes, the daemon reads from its env file.
const EnvFileLineMax = 1 << 20

var (
	errEnvKey            = localized.NewSentinel(clitext.HostFaultEnvKey, "not a variable name: letters, digits and _, not starting with a digit")
	errEnvValue          = localized.NewSentinel(clitext.HostFaultEnvValue, "a value holds no line break and no NUL byte")
	errEnvValueTooLong   = localized.NewSentinel(clitext.HostFaultEnvValueTooLong, "a value this long does not fit one line of the env file")
	errEnvNoFile         = localized.NewSentinel(clitext.HostFaultEnvNoFile, "no settings file to edit: run `export HERRSCHER_ENV_FILE=~/.config/herrscher/herrscher.env`, or start serve with --env-file pointing at yours")
	errEnvNoSuchKey      = localized.NewSentinel(clitext.HostFaultEnvNoSuchKey, "the settings file does not set this variable")
	errEnvNoSuchSecret   = localized.NewSentinel(clitext.HostFaultEnvNoSuchSecret, "the vault does not hold this secret: env get never shows the value of a secret variable, and a line written by hand in herrscher.env is applied as written")
	errEnvQuote          = localized.NewSentinel(clitext.HostFaultEnvQuote, "a value holding a single quote cannot also hold a double quote, a dollar, a backquote or a backslash")
	errEnvRequestOutside = localized.NewSentinel(clitext.HostFaultEnvRequestOutside, "env request is how a session asks the operator for a secret; from a terminal, run `herrscher env set`")
	errEnvRequestUnheard = localized.NewSentinel(clitext.HostFaultEnvRequestUnheard, "the daemon cannot reach the session's gateways yet, so nobody would read the request")
	errSecretSession     = localized.NewSentinel(clitext.HostFaultSecretFromSession, "a session never writes a secret or a variable it cannot read back: ask the operator with `env request`")
	envKeyPattern        = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

type envLine struct {
	raw   string
	key   string
	value string
}

type envDocument struct {
	lines []envLine
}

func readEnvDocument(path string) (envDocument, error) {
	buf, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return envDocument{}, nil
	}
	if err != nil {
		return envDocument{}, err
	}
	var doc envDocument
	for _, raw := range strings.Split(strings.TrimRight(string(buf), "\n"), "\n") {
		doc.lines = append(doc.lines, parsedEnvLine(raw))
	}
	return doc, nil
}

func parsedEnvLine(raw string) envLine {
	line := strings.TrimSpace(raw)
	if line == "" || strings.HasPrefix(line, "#") {
		return envLine{raw: raw}
	}
	if rest, exported := strings.CutPrefix(line, "export"); exported && rest != "" && (rest[0] == ' ' || rest[0] == '\t') {
		line = strings.TrimSpace(rest)
	}
	key, value, found := strings.Cut(line, "=")
	key = strings.TrimSpace(key)
	if !found || key == "" {
		return envLine{raw: raw}
	}
	return envLine{raw: raw, key: key, value: unquotedEnvValue(strings.TrimSpace(value))}
}

func unquotedEnvValue(raw string) string {
	if len(raw) >= quotedMinimum {
		if first := raw[0]; (first == '"' || first == '\'') && raw[len(raw)-1] == first {
			return raw[1 : len(raw)-1]
		}
	}
	return raw
}

func (d *envDocument) index(key string) int {
	return slices.IndexFunc(d.lines, func(line envLine) bool { return line.key == key })
}

func (d *envDocument) set(key, value string) error {
	quoted, err := quotedEnvValue(value)
	if err != nil {
		return err
	}
	line := envLine{raw: key + "=" + quoted, key: key, value: value}
	found := d.index(key)
	if found < 0 {
		d.lines = append(d.lines, line)
		return nil
	}
	d.lines[found] = line
	d.lines = slices.Concat(d.lines[:found+1], slices.DeleteFunc(slices.Clone(d.lines[found+1:]), func(later envLine) bool { return later.key == key }))
	return nil
}

func (d *envDocument) unset(key string) bool {
	before := len(d.lines)
	d.lines = slices.DeleteFunc(d.lines, func(line envLine) bool { return line.key == key })
	return len(d.lines) != before
}

func quotedEnvValue(value string) (string, error) {
	if !strings.ContainsAny(value, envQuotable) {
		return value, nil
	}
	if !strings.Contains(value, "'") {
		return "'" + value + "'", nil
	}
	if strings.ContainsAny(value, "\"$`\\") {
		return "", errEnvQuote
	}
	return `"` + value + `"`, nil
}

func (d *envDocument) write(path string) error {
	var out strings.Builder
	for _, line := range d.lines {
		out.WriteString(line.raw)
		out.WriteByte('\n')
	}
	return atomicfile.Write(path, []byte(out.String()), envFileMode)
}

func (d *envDocument) render(key string) (string, error) {
	var out []string
	for _, line := range d.lines {
		if line.key == "" || (key != "" && line.key != key) {
			continue
		}
		value := line.value
		if vault.IsSecretEnv(line.key) && value != "" {
			value = hiddenEnvValue
		}
		out = append(out, line.key+"="+value)
	}
	if key != "" && len(out) == 0 {
		return "", &envMissingError{Key: key}
	}
	return strings.Join(out, "\n"), nil
}

func checkEnvKey(key string) error {
	if !envKeyPattern.MatchString(key) {
		return errEnvKey
	}
	return nil
}

func checkStoredValue(key, value string) error {
	if vault.IsSecretEnv(key) {
		return checkEnvValueText(value)
	}
	return checkEnvFileValue(key, value)
}

func checkEnvValueText(value string) error {
	if strings.ContainsAny(value, "\r\n\x00") {
		return errEnvValue
	}
	return nil
}

func checkEnvFileValue(key, value string) error {
	if err := checkEnvValueText(value); err != nil {
		return err
	}
	if len(key)+len(value)+envLineFraming >= EnvFileLineMax {
		return errEnvValueTooLong
	}
	return nil
}

func refuseSecretFromSession(ctx context.Context, key string) error {
	if principalOf(ctx).Session != "" && vault.IsSecretEnv(key) {
		return errSecretSession
	}
	return nil
}

type noticeFunc func(session string, notice contracts.Notice)

type operatorChannel struct {
	reaches  func(session string) bool
	post     func(ctx context.Context, session string, notice contracts.Notice, ledger *operatorPostLedger) (func(context.Context) bool, bool, error)
	tell     func(ctx context.Context, session string, notice contracts.Notice)
	language func(session string) i18n.Language
	held     func() bool
}

type noticeSlot struct {
	mu       sync.Mutex
	notify   noticeFunc
	operator operatorChannel
	held     []contracts.Notice
}

func (s *noticeSlot) bind(notify noticeFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notify = notify
}

func (s *noticeSlot) bindOperator(channel operatorChannel) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.operator = channel
}

func (s *noticeSlot) send(session string, notice contracts.Notice) bool {
	return s.deliver(func() noticeFunc { return s.notify }, session, notice)
}

func (s *noticeSlot) hold(notice contracts.Notice) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.held = append(s.held, notice)
}

func (s *noticeSlot) deliverHeldTo(sessions []string) {
	s.mu.Lock()
	if len(s.held) == 0 || s.notify == nil || len(sessions) == 0 {
		s.mu.Unlock()
		return
	}
	pending := s.held
	s.held = nil
	s.mu.Unlock()
	for _, session := range sessions {
		for _, notice := range pending {
			s.send(session, notice)
		}
	}
}

func (s *noticeSlot) deliverHeld(session string) {
	s.mu.Lock()
	if len(s.held) == 0 || s.notify == nil {
		s.mu.Unlock()
		return
	}
	pending := s.held
	s.held = nil
	s.mu.Unlock()
	for _, notice := range pending {
		s.send(session, notice)
	}
}

func (s *noticeSlot) operatorFor() operatorChannel {
	if s == nil {
		return operatorChannel{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.operator
}

func (s *noticeSlot) quietActive() bool {
	channel := s.operatorFor()
	return channel.held != nil && channel.held()
}

func (s *noticeSlot) reachesOperator(session string) bool {
	channel := s.operatorFor()
	return channel.reaches != nil && channel.post != nil && channel.reaches(session)
}

func (s *noticeSlot) postToOperator(ctx context.Context, session string, notice contracts.Notice, ledger *operatorPostLedger) (func(context.Context) bool, bool, error) {
	channel := s.operatorFor()
	if channel.post == nil {
		return func(context.Context) bool { return true }, false, nil
	}
	withdraw, posted, err := channel.post(ctx, session, notice, ledger)
	if errors.Is(err, errLinkUnrecorded) {
		s.send(session, contracts.Notice{Code: contracts.CodeConnectorLinkUnrecorded})
	}
	return withdraw, posted, err
}

func (s *noticeSlot) languageOf(session string) i18n.Language {
	if channel := s.operatorFor(); channel.language != nil {
		return channel.language(session)
	}
	return i18n.English
}

func (s *noticeSlot) tellOperator(ctx context.Context, session string, notice contracts.Notice) {
	if channel := s.operatorFor(); channel.tell != nil {
		channel.tell(ctx, session, notice)
	}
}

func (s *noticeSlot) deliver(pick func() noticeFunc, session string, notice contracts.Notice) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	notify := pick()
	s.mu.Unlock()
	if notify == nil {
		return false
	}
	notify(session, notice)
	return true
}

const envResource = contracts.Resource(nsEnv)

func envFamilyNode(cliMessages *clitext.Messages, lang languageSource, path func() string, edits *editLock, notices *noticeSlot) (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(nsEnv), contracts.RoleOperator,
		contracts.Leaf(name("get"), contracts.EffectRead, envGetRun(path)).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).
			ValueParam(paramKey, clitext.CmdParamEnvKey, false),
		contracts.Leaf(name("request"), contracts.EffectSend, envRequestRun(cliMessages, lang, notices)).Role(contracts.RoleMember).Sessions(contracts.SessionAll).Announced(false).Access(envResource).
			Param(paramKey, clitext.CmdParamEnvKey, true).
			ValueParam(paramReason, clitext.CmdParamEnvReason, false),
		contracts.Leaf(name("set"), contracts.EffectAdmin, envSetRun(cliMessages, lang, path, edits)).Stewards(contracts.SessionAsks).Access(envResource).
			Param(paramKey, clitext.CmdParamEnvKey, true).
			Param(paramValue, clitext.CmdParamEnvValue, true),
		contracts.Leaf(name("unset"), contracts.EffectAdmin, envUnsetRun(cliMessages, lang, path, edits)).Stewards(contracts.SessionAsks).Access(envResource).
			Param(paramKey, clitext.CmdParamEnvKey, true),
	)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func envRequestRun(cliMessages *clitext.Messages, lang languageSource, notices *noticeSlot) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		key := strings.TrimSpace(input.Get(paramKey))
		if err := checkEnvKey(key); err != nil {
			return contracts.Result{}, err
		}
		session := principalOf(ctx).Session
		if session == "" {
			return contracts.Result{}, errEnvRequestOutside
		}
		if !notices.send(session, contracts.Notice{Code: contracts.CodeDaemonEnvRequested, Args: []contracts.Arg{contracts.Text(keyParam, key), contracts.Text(reasonParam, strings.TrimSpace(input.Get(paramReason)))}}) {
			return contracts.Result{}, errEnvRequestUnheard
		}
		return contracts.DataResult(replyText(cliMessages, lang()).Text(clitext.HostEnvRequested, clitext.Params{clitext.ParamKey: key})), nil
	}
}

func envGetRun(path func() string) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		file := path()
		if file == "" {
			return contracts.Result{}, errEnvNoFile
		}
		doc, err := readEnvDocument(file)
		if err != nil {
			return contracts.Result{}, err
		}
		secrets, err := vault.EnvNames(ctx, vault.DefaultDir())
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(renderEnv(doc, secrets, strings.TrimSpace(firstOf(input.Get(paramKey), input.Rest))))
	}
}

type envMissingError struct {
	Key string
}

func (e *envMissingError) Error() string {
	return errEnvNoSuchKey.Error()
}

func (e *envMissingError) Unwrap() error {
	return errEnvNoSuchKey
}

func (e *envMissingError) Notice() contracts.Notice {
	return (&NotFoundError{Kind: kindVariable, Name: e.Key}).Notice()
}

func renderEnv(doc envDocument, secrets []string, key string) (string, error) {
	if key != "" && vault.IsSecretEnv(key) {
		if !slices.Contains(secrets, key) {
			return "", errEnvNoSuchSecret
		}
		return key + "=" + hiddenEnvValue, nil
	}
	text, err := doc.render(key)
	if err != nil || key != "" {
		return text, err
	}
	var lines []string
	if text != "" {
		lines = append(lines, text)
	}
	for _, name := range secrets {
		lines = append(lines, name+"="+hiddenEnvValue)
	}
	return strings.Join(lines, "\n"), nil
}

func envSetRun(cliMessages *clitext.Messages, lang languageSource, path func() string, edits *editLock) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		key, value := strings.TrimSpace(input.Get(paramKey)), input.Get(paramValue)
		if err := refuseSecretFromSession(ctx, key); err != nil {
			return contracts.Result{}, err
		}
		if err := checkStoredValue(key, value); err != nil {
			return contracts.Result{}, err
		}
		if vault.IsSecretEnv(key) {
			if err := checkEnvKey(key); err != nil {
				return contracts.Result{}, err
			}
			return cli.Data(editVault(ctx, cliMessages, lang(), true, func(opened *vault.Editor) (string, error) {
				if err := opened.Set(vault.EnvName(key), vault.EnvKind, value); err != nil {
					return "", err
				}
				return vaultReply(cliMessages, lang(), clitext.HostEnvVaultSet, clitext.Params{clitext.ParamKey: key}, opened.Home())
			}))
		}
		return cli.Data(editEnv(cliMessages, lang, path(), key, clitext.HostConfigSet, edits, func(doc *envDocument) error {
			return doc.set(key, value)
		}))
	}
}

func envUnsetRun(cliMessages *clitext.Messages, lang languageSource, path func() string, edits *editLock) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		key := strings.TrimSpace(input.Get(paramKey))
		if err := refuseSecretFromSession(ctx, key); err != nil {
			return contracts.Result{}, err
		}
		if vault.IsSecretEnv(key) {
			return cli.Data(unsetVaultEnv(ctx, cliMessages, lang(), key))
		}
		return cli.Data(editEnv(cliMessages, lang, path(), key, clitext.HostConfigUnset, edits, func(doc *envDocument) error {
			if !doc.unset(key) {
				return &envMissingError{Key: key}
			}
			return nil
		}))
	}
}

func unsetVaultEnv(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, key string) (string, error) {
	return editVault(ctx, cliMessages, lang, false, func(opened *vault.Editor) (string, error) {
		if err := opened.Remove(vault.EnvName(key)); err != nil {
			if errors.Is(err, vault.ErrNotFound) {
				return "", errEnvNoSuchSecret
			}
			return "", err
		}
		return vaultReply(cliMessages, lang, clitext.HostEnvVaultUnset, clitext.Params{clitext.ParamKey: key}, opened.Home())
	})
}

func editEnv(cliMessages *clitext.Messages, lang languageSource, path, key string, done clitext.Key, edits *editLock, edit func(*envDocument) error) (string, error) {
	if path == "" {
		return "", errEnvNoFile
	}
	if err := checkEnvKey(key); err != nil {
		return "", err
	}
	release := edits.hold(path)
	defer release()
	doc, err := readEnvDocument(path)
	if err != nil {
		return "", err
	}
	if editErr := edit(&doc); editErr != nil {
		return "", editErr
	}
	if writeErr := doc.write(path); writeErr != nil {
		return "", writeErr
	}
	return replyText(cliMessages, lang()).Text(done, clitext.Params{clitext.ParamKey: key, clitext.ParamPath: path}), nil
}

func daemonEnvFile() string {
	if explicit := strings.TrimSpace(os.Getenv(envFileVar)); explicit != "" {
		return explicit
	}
	return serviceEnvFileIfPresent()
}

func serviceEnvFileIfPresent() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	path := service.DefaultEnvFile(home)
	if _, statErr := os.Stat(path); statErr != nil {
		return ""
	}
	return path
}
