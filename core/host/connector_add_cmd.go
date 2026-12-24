package host

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/shellquote"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

// Parameter names of the connector add command that the terminal reads by name.
const (
	ConnectorAddParamKind    = paramConnectorKind
	ConnectorAddParamFolders = paramConnectorFolders
	ConnectorAddParamAgents  = paramConnectorAgents
	ConnectorAddParamDefault = connDefaultParam
)

const (
	connectorSecretEnvSuffix = "-env"
	paramConnectorKind       = "kind"
	paramConnectorFolders    = "folders"
	paramConnectorAgents     = "agents"
	paramGlobalJSON          = "json"
	connectorSignInWait      = 10 * time.Minute
	operatorWithdrawWait     = 30 * time.Second
	plainSettingPunctuation  = "._/:@+=-"
	noticeParamFamily        = "Family"
	noticeParamInstance      = "Instance"
	noticeParamKind          = "Kind"
	noticeParamLink          = "Link"
	noticeParamCommand       = "Command"
)

var (
	errConnectorAddOutside    = localized.NewSentinel(clitext.HostFaultConnectorAddOutside, "add from the daemon is how a session asks the operator for an instance; from a terminal, run `herrscher <family> add`")
	errConnectorAddParameter  = localized.NewSentinel(clitext.HostFaultConnectorAddParameter, "add takes a name, --kind, --folders, --agents and the settings of the kinds that are not secret; never a secret, which the operator types in a terminal")
	errConnectorAddKind       = localized.NewSentinel(clitext.HostFaultConnectorAddKind, "add needs --kind")
	errConnectorAddValue      = localized.NewSentinel(clitext.HostFaultConnectorAddValue, "an add setting holds a character other than ASCII letters, digits and . _ / : @ + = -")
	errConnectorAddFolder     = localized.NewSentinel(clitext.HostFaultConnectorAddFolder, "an add folder holds a backquote")
	errConnectorSignInBusy    = localized.NewSentinel(clitext.HostFaultConnectorSignInBusy, "another sign in is waiting for the operator: try again once it ends")
	errConnectorSignInLate    = localized.NewSentinel(clitext.HostFaultConnectorSignInLate, "the operator did not sign in before the deadline, so nothing was connected")
	errConnectorSignInNowhere = localized.NewSentinel(clitext.HostFaultConnectorSignInNowhere, "none of the session's gateways can post a message that no session reads, so the sign in link has nowhere safe to go: connect the instance from a terminal with `herrscher <family> add`")
)

type addRequest struct {
	name        contracts.ConnectorName
	kind        contracts.ConnectorKind
	folders     []string
	access      connectors.Access
	settings    []addSetting
	makeDefault bool
}

type addSetting struct {
	key   string
	value string
}

func addSettingKeys(connector *contracts.Connector) []string {
	var keys []string
	kinds := connector.Kinds()
	for index := range kinds {
		for _, setting := range kinds[index].Settings {
			if !setting.Secret && !slices.Contains(keys, setting.Key) {
				keys = append(keys, setting.Key)
			}
		}
	}
	return keys
}

func addSecretKeys(connector *contracts.Connector) []string {
	var keys []string
	kinds := connector.Kinds()
	for index := range kinds {
		for _, setting := range kinds[index].Settings {
			if setting.Secret && !slices.Contains(keys, setting.Key) {
				keys = append(keys, setting.Key)
			}
		}
	}
	return keys
}

func addSettingHelp(connector *contracts.Connector, key string) string {
	kinds := connector.Kinds()
	for index := range kinds {
		for _, setting := range kinds[index].Settings {
			if setting.Key == key {
				return setting.Help
			}
		}
	}
	return ""
}

// ConnectorSecretEnvParam names the terminal flag that carries the environment variable of a secret setting.
func ConnectorSecretEnvParam(key string) string {
	return key + connectorSecretEnvSuffix
}

func (v *connectorVerbs) addDeclared() []string {
	return append([]string{paramName, paramConnectorKind, paramConnectorFolders, paramConnectorAgents, connDefaultParam, paramGlobalJSON}, addSettingKeys(v.connector())...)
}

func declareAddParams(leaf contracts.LeafNode, connector *contracts.Connector, terminal bool) contracts.LeafNode {
	leaf = leaf.ValueParam(paramName, clitext.CmdParamConnectorNew, false).
		ValueParam(paramConnectorKind, clitext.CmdParamConnectorKind, false).
		ValueParam(paramConnectorFolders, clitext.CmdParamConnectorFolders, false).
		ValueParam(paramConnectorAgents, clitext.CmdParamConnectorAgents, false).
		Param(connDefaultParam, clitext.CmdParamConnectionDefault, false)
	for _, key := range addSettingKeys(connector) {
		leaf = leaf.ValueParam(key, addSettingHelp(connector, key), false)
	}
	if terminal {
		for _, key := range addSecretKeys(connector) {
			leaf = leaf.ValueParam(ConnectorSecretEnvParam(key), "", false)
		}
	}
	return leaf
}

func (v *connectorVerbs) addLeaf(tree *connectorTree) contracts.LeafNode {
	leaf := hostLeaf(tree, verbAdd, contracts.EffectWrite, gateAsk(), v.add)
	return declareAddParams(leaf, v.connector(), false).
		Bound(connectorSignInWait + operatorWithdrawWait).
		Reconciled(false)
}

func terminalAddLeaf(connector *contracts.Connector) (contracts.LeafNode, error) {
	name, err := contracts.ParseName(verbAdd)
	if err != nil {
		return contracts.LeafNode{}, err
	}
	leaf := contracts.Leaf(name, contracts.EffectWrite, cli.ParseOnly).Role(contracts.RoleOperator)
	return declareAddParams(leaf, connector, true), nil
}

// ParseConnectorAdd analyses the arguments of a terminal connector add against its declaration, without any daemon state.
func ParseConnectorAdd(messages *clitext.Messages, connector *contracts.Connector, args []string) (contracts.Input, error) {
	node, err := terminalAddLeaf(connector)
	if err != nil {
		return contracts.Input{}, err
	}
	_, input, err := cli.ParseNode(messages, node, append([]string{verbAdd}, cli.BareSwitches(args, connDefaultParam)...))
	return input, err
}

func (v *connectorVerbs) refuseUndeclaredAddFlags(args []string) error {
	declared := v.addDeclared()
	for _, token := range args {
		if !strings.HasPrefix(token, "-") {
			continue
		}
		flag, _, _ := strings.Cut(strings.TrimLeft(token, "-"), "=")
		if !slices.Contains(declared, flag) {
			return errConnectorAddParameter
		}
	}
	return nil
}

func addName(input contracts.Input) (contracts.ConnectorName, error) {
	rawName := strings.TrimSpace(input.Get(paramName))
	rest := input.Rest
	if rawName == "" && len(rest) > 0 {
		rawName, rest = strings.TrimSpace(rest[0]), rest[1:]
	}
	if len(rest) > 0 {
		return contracts.ConnectorName{}, errConnectorAddParameter
	}
	if rawName == "" {
		return contracts.ConnectorName{}, errConnectorNameMissing
	}
	return contracts.ParseConnectorName(rawName)
}

func (v *connectorVerbs) parseAddInput(input contracts.Input) (addRequest, error) {
	var request addRequest
	var err error
	if request.name, err = addName(input); err != nil {
		return addRequest{}, err
	}
	rawKind := strings.TrimSpace(input.Get(paramConnectorKind))
	if rawKind == "" {
		return addRequest{}, errConnectorAddKind
	}
	kind, known := v.service.Kind(rawKind)
	if !known {
		return addRequest{}, &unknownKindError{Family: v.family, Value: rawKind, Known: kindNames(v.connector())}
	}
	request.kind = kind
	request.access = connectors.AccessNone
	if agents := strings.TrimSpace(input.Get(paramConnectorAgents)); agents != "" {
		if request.access, err = connectors.ParseAccess(agents); err != nil {
			return addRequest{}, err
		}
	}
	rawFolders := input.Get(paramConnectorFolders)
	if strings.ContainsRune(rawFolders, '`') {
		return addRequest{}, errConnectorAddFolder
	}
	if request.folders, err = connectors.ParseFolders(rawFolders); err != nil {
		return addRequest{}, err
	}
	if request.settings, err = v.addSettings(input); err != nil {
		return addRequest{}, err
	}
	request.makeDefault = input.Bool(connDefaultParam)
	return request, request.requireSettings()
}

func (v *connectorVerbs) addSettings(input contracts.Input) ([]addSetting, error) {
	var settings []addSetting
	for _, key := range addSettingKeys(v.connector()) {
		value := strings.TrimSpace(input.Get(key))
		if value == "" {
			continue
		}
		if !plainSettingValue(value) {
			return nil, errConnectorAddValue
		}
		settings = append(settings, addSetting{key: key, value: value})
	}
	return settings, nil
}

var errConnectorAddSetting = localized.NewSentinel(clitext.HostFaultConnectorAddSetting, "add needs every setting that is not a secret and that its kind requires")

type missingSettingError struct {
	Kind    string
	Setting string
}

func (e *missingSettingError) Error() string {
	return "kind " + e.Kind + " needs --" + e.Setting
}

func (e *missingSettingError) Unwrap() error { return errConnectorAddSetting }

func (r addRequest) requireSettings() error {
	for _, setting := range r.kind.Settings {
		if setting.Secret || !setting.Required {
			continue
		}
		if !slices.ContainsFunc(r.settings, func(given addSetting) bool { return given.key == setting.Key }) {
			return &missingSettingError{Kind: r.kind.Name, Setting: setting.Key}
		}
	}
	return nil
}

func plainSettingValue(value string) bool {
	return !strings.ContainsFunc(value, func(char rune) bool {
		plain := (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || strings.ContainsRune(plainSettingPunctuation, char)
		return !plain
	})
}

func (r addRequest) instance() connectors.Instance {
	instance := connectors.Instance{Name: r.name.String(), Kind: r.kind.Name, Folders: r.folders, Default: r.access}
	for _, setting := range r.settings {
		if slices.ContainsFunc(r.kind.Settings, func(declared contracts.ConnectorSetting) bool { return declared.Key == setting.key }) {
			if instance.Settings == nil {
				instance.Settings = make(map[string]string)
			}
			instance.Settings[setting.key] = setting.value
		}
	}
	return instance
}

func (r addRequest) operatorCommand(family string) string {
	words := []string{"herrscher", family, verbAdd, r.name.String(), "--kind", r.kind.Name}
	if len(r.folders) > 0 {
		words = append(words, "--folders", shellquote.Word(strings.Join(r.folders, ",")))
	}
	if r.access != connectors.AccessNone {
		words = append(words, "--agents", r.access.String())
	}
	for _, setting := range r.settings {
		words = append(words, "--"+setting.key, shellquote.Word(setting.value))
	}
	if r.makeDefault {
		words = append(words, "--"+connDefaultParam)
	}
	return strings.Join(words, " ")
}

func (v *connectorVerbs) guardAdd(ctx context.Context, session string, input contracts.Input, args []string) error {
	if err := v.refuseUndeclaredAddFlags(args); err != nil {
		return err
	}
	request, err := v.parseAddInput(input)
	if err != nil {
		return err
	}
	caller, err := connectorCallerOf(v.store, authz.SessionPrincipal(session))
	if err != nil {
		return err
	}
	if caller.Incarnation == "" {
		return connectors.ErrNoIncarnation
	}
	if interactiveSignIn(request.kind) {
		if err := v.ledger.verify(); err != nil {
			return err
		}
	}
	if interactiveSignIn(request.kind) && !v.notices.reachesOperator(session) {
		return errConnectorSignInNowhere
	}
	return v.service.Free(ctx, request.name)
}

func (v *connectorVerbs) add(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	caller, err := v.caller(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	if caller.Session == "" {
		return contracts.Result{}, errConnectorAddOutside
	}
	if caller.Incarnation == "" {
		return contracts.Result{}, connectors.ErrNoIncarnation
	}
	request, err := v.parseAddInput(input)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := v.service.CheckPeers(contracts.PluginConfig{Settings: request.instance().Settings}); err != nil {
		return contracts.Result{}, err
	}
	if err := v.service.Free(ctx, request.name); err != nil {
		return contracts.Result{}, err
	}
	switch {
	case interactiveSignIn(request.kind):
		return v.signIn(ctx, caller, request)
	case request.kind.SignIn == contracts.SignInNone:
		return v.addPlain(ctx, caller, request)
	}
	return v.askOperatorToAdd(ctx, caller, request)
}

func (v *connectorVerbs) addPlain(ctx context.Context, caller connectors.Caller, request addRequest) (contracts.Result, error) {
	instance := request.instance()
	err := v.checkClaim(caller, request)
	if err == nil {
		err = v.service.Add(ctx, instance, nil)
	}
	if err == nil {
		err = v.attach(ctx, caller, request)
	}
	if journalErr := v.service.RecordAdd(ctx, caller, instance.Name, connectors.OutcomeDone, err); journalErr != nil {
		return contracts.Result{}, journalErr
	}
	return contracts.DataResult(v.text(ctx, clitext.HostConnectorSignedIn, clitext.Params{clitext.ParamInstance: instance.Name, clitext.ParamKind: instance.Kind, clitext.ParamAccess: instance.Default.String()})), nil
}

func (v *connectorVerbs) askOperatorToAdd(ctx context.Context, caller connectors.Caller, request addRequest) (contracts.Result, error) {
	notice := contracts.Notice{Code: contracts.CodeConnectorAddRequested, Args: []contracts.Arg{contracts.Text(noticeParamFamily, v.family), contracts.Text(noticeParamInstance, request.name.String()), contracts.Text(noticeParamKind, request.kind.Name), contracts.Text(noticeParamCommand, request.operatorCommand(v.family))}}
	if !v.notices.send(caller.Session, notice) {
		return contracts.Result{}, errEnvRequestUnheard
	}
	if err := v.service.RecordAdd(ctx, caller, request.name.String(), connectors.OutcomeRequested, nil); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(v.text(ctx, clitext.HostConnectorAddRequested, clitext.Params{clitext.ParamInstance: request.name.String(), clitext.ParamKind: request.kind.Name})), nil
}

func interactiveSignIn(kind contracts.ConnectorKind) bool {
	return kind.Linked || kind.SignIn == contracts.SignInOAuth
}

func (v *connectorVerbs) signIn(ctx context.Context, caller connectors.Caller, request addRequest) (contracts.Result, error) {
	if !v.signIns.TryLock() {
		return contracts.Result{}, errConnectorSignInBusy
	}
	defer v.signIns.Unlock()
	if err := v.ledger.verify(); err != nil {
		return contracts.Result{}, err
	}
	if !v.notices.reachesOperator(caller.Session) {
		return contracts.Result{}, errConnectorSignInNowhere
	}
	instance := request.instance()
	err := v.checkClaim(caller, request)
	if err == nil {
		err = v.signInAndAdd(ctx, caller, request, instance)
	}
	if err == nil {
		err = v.attach(ctx, caller, request)
	}
	if journalErr := v.service.RecordAdd(ctx, caller, instance.Name, connectors.OutcomeDone, err); journalErr != nil {
		return contracts.Result{}, journalErr
	}
	return contracts.DataResult(v.text(ctx, clitext.HostConnectorSignedIn, clitext.Params{clitext.ParamInstance: instance.Name, clitext.ParamKind: instance.Kind, clitext.ParamAccess: instance.Default.String()})), nil
}

func (v *connectorVerbs) signInAndAdd(ctx context.Context, caller connectors.Caller, request addRequest, instance connectors.Instance) error {
	if request.kind.SignIn == contracts.SignInOAuth {
		return v.runOAuthSignIn(ctx, caller.Session, instance)
	}
	return v.runSignIn(ctx, caller.Session, instance)
}

func (v *connectorVerbs) ownerOf(caller connectors.Caller) (string, error) {
	if caller.Session == "" {
		return state.LocalPersonID, nil
	}
	return requiredPersonOf(v.store, authz.SessionPrincipal(caller.Session))
}

func (v *connectorVerbs) checkClaim(caller connectors.Caller, request addRequest) error {
	owner, err := v.ownerOf(caller)
	if err != nil {
		return err
	}
	return v.store.CheckNewConnection(connectorConnectionID(v.family, request.name.String()), owner)
}

func (v *connectorVerbs) attach(ctx context.Context, caller connectors.Caller, request addRequest) error {
	name := request.name.String()
	owner, ownerErr := v.ownerOf(caller)
	if ownerErr != nil {
		return ownerErr
	}
	err := v.store.AttachConnection(connectorConnectionID(v.family, name), v.family, owner, request.makeDefault)
	if err == nil {
		return nil
	}
	_, removeErr := v.remover.Remove(context.WithoutCancel(ctx), name)
	return errors.Join(err, removeErr)
}

func (v *connectorVerbs) runSignIn(ctx context.Context, session string, instance connectors.Instance) error {
	return v.runLinked(ctx, session, instance, func(signInCtx context.Context, link func(notice contracts.Notice)) error {
		run := contracts.SignInRun{
			Link: func(linkURL, _ string) {
				link(connectorSignInNotice(v.family, instance, linkURL))
			},
			Text: v.pluginText(v.notices.languageOf(session)),
		}
		return v.service.SignInRecorded(signInCtx, instance, run, func(write func() error) error { return write() })
	})
}

func (v *connectorVerbs) runOAuthSignIn(ctx context.Context, session string, instance connectors.Instance) error {
	return v.runLinked(ctx, session, instance, func(signInCtx context.Context, link func(notice contracts.Notice)) error {
		text := v.pluginText(v.notices.languageOf(session))
		pages := connectors.OAuthPages{Success: text(clitext.ConnectorOAuthPageSuccess, nil), Failure: text(clitext.ConnectorOAuthPageFailure, nil)}
		return v.service.ConnectOAuth(signInCtx, instance, func(authURL string) { link(connectorSignInOAuthNotice(v.family, instance, authURL)) }, pages, nil)
	})
}

func connectorSignInNotice(family string, instance connectors.Instance, link string) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeConnectorSignIn, Args: []contracts.Arg{
		contracts.Text(noticeParamFamily, family),
		contracts.Text(noticeParamInstance, instance.Name),
		contracts.Text(noticeParamKind, instance.Kind),
		contracts.Text(noticeParamLink, link),
	}}
}

func connectorSignInOAuthNotice(family string, instance connectors.Instance, link string) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeConnectorSignInOAuth, Args: []contracts.Arg{
		contracts.Text(noticeParamFamily, family),
		contracts.Text(noticeParamInstance, instance.Name),
		contracts.Text(noticeParamKind, instance.Kind),
		contracts.Text(noticeParamLink, link),
	}}
}

func (v *connectorVerbs) runLinked(ctx context.Context, session string, instance connectors.Instance, sign func(signInCtx context.Context, link func(notice contracts.Notice)) error) error {
	timed, cancel := context.WithTimeoutCause(ctx, connectorSignInWait, errConnectorSignInLate)
	defer cancel()
	signInCtx, abort := context.WithCancelCause(timed)
	defer abort(nil)
	links := &operatorLinks{}
	defer func() {
		links.close()
		if !links.withdraw(ctx) {
			v.notices.tellOperator(context.WithoutCancel(ctx), session, contracts.Notice{Code: contracts.CodeConnectorSignInLinkStays, Args: []contracts.Arg{contracts.Text(noticeParamFamily, v.family), contracts.Text(noticeParamInstance, instance.Name)}})
		}
	}()
	onLink := func(notice contracts.Notice) {
		links.post(func() (func(context.Context) bool, bool, error) {
			return v.notices.postToOperator(signInCtx, session, notice, v.ledger)
		}, func(err error) { abort(signInRefusal(err)) })
	}
	err := sign(signInCtx, onLink)
	if cause := context.Cause(signInCtx); err != nil && cause != nil {
		err = errors.Join(cause, err)
	}
	return err
}

type operatorLinks struct {
	mu        sync.Mutex
	closed    bool
	withdraws []func(context.Context) bool
	wait      time.Duration
}

func signInRefusal(err error) error {
	if errors.Is(err, errLinkUnconfirmed) {
		return errLinkUnconfirmed
	}
	return errConnectorSignInNowhere
}

func (l *operatorLinks) post(send func() (func(context.Context) bool, bool, error), refused func(error)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		slog.Warn("a sign in handed a link after it ended, which was not posted")
		return
	}
	withdraw, posted, err := send()
	l.withdraws = append(l.withdraws, withdraw)
	if !posted {
		refused(err)
	}
}

func (l *operatorLinks) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
}

func (l *operatorLinks) withdraw(ctx context.Context) bool {
	l.mu.Lock()
	withdraws := l.withdraws
	l.withdraws = nil
	l.mu.Unlock()
	wait := l.wait
	if wait == 0 {
		wait = operatorWithdrawWait
	}
	withdrawCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), wait)
	defer cancel()
	withdrawn := true
	for _, withdraw := range withdraws {
		var done bool
		if !runWithin(withdrawCtx, func() { done = withdraw(withdrawCtx) }) {
			return false
		}
		withdrawn = done && withdrawn
	}
	return withdrawn
}

type unknownKindError struct {
	Family string
	Value  string
	Known  []string
}

func (e *unknownKindError) Error() string {
	return e.Family + " kind " + strconv.Quote(e.Value) + " is none of " + clitext.Choices(e.Known).Text(i18n.English)
}

func kindNames(connector *contracts.Connector) []string {
	kinds := connector.Kinds()
	names := make([]string, 0, len(kinds))
	for index := range kinds {
		names = append(names, kinds[index].Name)
	}
	return names
}
