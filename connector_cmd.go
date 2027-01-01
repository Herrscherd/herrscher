package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/term"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/operatorterminal"
	"github.com/Herrscherd/herrscher/core/statedir"
)

const connectorSubAdd = "add"

var (
	errConnectorUsage   = errors.New("connector add usage")
	errConnectorSecret  = errors.New("no secret given")
	errConnectorSetting = errors.New("a setting is missing or unsafe")
)

type connectorAdd struct {
	name        contracts.ConnectorName
	kind        connector.Kind
	folders     []string
	access      connectors.Access
	settings    map[string]string
	envs        map[string]string
	makeDefault bool
}

func terminalConnector(family string) (*connector.Connector, bool) {
	for _, conn := range operatorterminal.Connectors() {
		if conn.Family() == family {
			return conn, true
		}
	}
	return nil, false
}

func runConnector(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, conn *connector.Connector, args []string) error {
	inSession := os.Getenv(envx.CommandSocketVar) != ""
	if len(args) > 0 && args[0] == connectorSubAdd && !inSession {
		return runConnectorAdd(ctx, layout, messages, conn, args[1:])
	}
	if !inSession {
		args = absoluteLocalPaths(args, localParams(conn))
	}
	return runForwarded(ctx, layout, messages, conn.Family(), args)
}

func localParams(conn *connector.Connector) []string {
	var flags []string
	for _, spec := range conn.Operations() {
		for _, param := range spec.Params {
			if param.Role == connector.ParamLocalSource || param.Role == connector.ParamLocalSink {
				flags = append(flags, "--"+param.Name)
			}
		}
	}
	return flags
}

func absoluteLocalPaths(args, locals []string) []string {
	out := make([]string, 0, len(args))
	for index := 0; index < len(args); index++ {
		token := args[index]
		name, value, inline := strings.Cut(token, "=")
		if !slices.Contains(locals, name) {
			out = append(out, token)
			continue
		}
		if !inline {
			if index+1 >= len(args) {
				out = append(out, token)
				continue
			}
			index++
			value = args[index]
		}
		out = append(out, name+"="+absoluteOf(value))
	}
	return out
}

func absoluteOf(path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

func connectorUsage(messages *clitext.Messages, lang i18n.Language, conn *connector.Connector) error {
	var kinds []string
	var lines strings.Builder
	declared := conn.Kinds()
	for index := range declared {
		kind := &declared[index]
		kinds = append(kinds, kind.Name)
		if len(kind.Settings) == 0 {
			continue
		}
		words := []string{" ", kind.Name + ":"}
		for _, setting := range kind.Settings {
			switch {
			case setting.Secret:
				words = append(words, "["+"--"+connectorcmd.SecretEnvParam(setting.Key)+" VAR]")
			case setting.Required:
				words = append(words, "--"+setting.Key, "<"+setting.Key+">")
			default:
				words = append(words, "["+"--"+setting.Key+" <"+setting.Key+">]")
			}
		}
		lines.WriteString(strings.Join(words, " ") + "\n")
	}
	params := clitext.Params{clitext.ParamFamily: conn.Family(), clitext.ParamKind: clitext.Pipes(kinds), clitext.ParamUsage: lines.String()}
	return renderError(messages, lang, errConnectorUsage, clitext.ConnectorUsage, params)
}

func connectorAddFromArgs(messages *clitext.Messages, lang i18n.Language, conn *connector.Connector, args []string) (connectorAdd, error) {
	input, err := connectorcmd.ParseTerminalAdd(messages, conn, args)
	if err != nil || len(input.Rest) != 1 {
		return connectorAdd{}, connectorUsage(messages, lang, conn)
	}
	request := connectorAdd{settings: make(map[string]string), envs: make(map[string]string), makeDefault: input.Bool(connectorcmd.ParamDefault)}
	if request.name, err = contracts.ParseConnectorName(input.Rest[0]); err != nil {
		return connectorAdd{}, err
	}
	rawKind := input.Get(connectorcmd.ParamKind)
	kinds := conn.Kinds()
	index := slices.IndexFunc(kinds, func(declared connector.Kind) bool { return declared.Name == rawKind })
	if index < 0 {
		return connectorAdd{}, connectorUsage(messages, lang, conn)
	}
	request.kind = kinds[index]
	agents, given := input.Lookup(connectorcmd.ParamAgents)
	if !given {
		agents = "none"
	}
	if request.access, err = connectors.ParseAccess(agents); err != nil {
		return connectorAdd{}, err
	}
	if request.folders, err = connectors.ParseFolders(input.Get(connectorcmd.ParamFolders)); err != nil {
		return connectorAdd{}, err
	}
	if err := request.takeSettings(messages, lang, conn.Family(), input); err != nil {
		return connectorAdd{}, err
	}
	return request, nil
}

func (r *connectorAdd) takeSettings(messages *clitext.Messages, lang i18n.Language, family string, input command.Input) error {
	for _, setting := range r.kind.Settings {
		if setting.Secret {
			if named := input.Get(connectorcmd.SecretEnvParam(setting.Key)); named != "" {
				r.envs[setting.Key] = named
			}
			continue
		}
		value := strings.TrimSpace(input.Get(setting.Key))
		switch {
		case value == "" && setting.Required:
			return renderError(messages, lang, errConnectorSetting, clitext.ConnectorSettingMissing, clitext.Params{clitext.ParamKind: r.kind.Name, clitext.ParamFamily: family, clitext.ParamName: setting.Key})
		case value == "":
		case !safeSettingValue(value):
			return renderError(messages, lang, errConnectorSetting, clitext.ConnectorSettingValue, clitext.Params{clitext.ParamName: setting.Key})
		default:
			r.settings[setting.Key] = value
		}
	}
	return nil
}

func safeSettingValue(value string) bool {
	return !strings.ContainsFunc(value, func(char rune) bool {
		return unicode.IsSpace(char) || unicode.IsControl(char)
	})
}

func (r *connectorAdd) instance() connectors.Instance {
	instance := connectors.Instance{Name: r.name.String(), Kind: r.kind.Name, Folders: r.folders, Default: r.access}
	if len(r.settings) > 0 {
		instance.Settings = r.settings
	}
	return instance
}

func runConnectorAdd(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, conn *connector.Connector, args []string) error {
	lang := clitext.ClientLanguage()
	request, err := connectorAddFromArgs(messages, lang, conn, args)
	if err != nil {
		return err
	}
	service := operatorterminal.ConnectorService(statedir.DefaultStatePath(), conn)
	terminal := operatorterminal.Connector(messages, statedir.DefaultStatePath(), conn)
	instance := request.instance()
	err = terminal.Add(ctx, request.name, func(commit connectors.Commit) error {
		return connectInstance(ctx, messages, lang, service, request, instance, commit)
	})
	if err != nil {
		return err
	}
	params := clitext.Params{clitext.ParamInstance: instance.Name, clitext.ParamKind: instance.Kind, clitext.ParamAccess: instance.Default.String(), clitext.ParamFamily: conn.Family()}
	if err := writeText(os.Stdout, messages.For(lang), clitext.ConnectorAdded, params); err != nil {
		return err
	}
	if !request.makeDefault {
		return nil
	}
	connectorID := conn.Family() + ":" + instance.Name
	if err := runForwarded(ctx, layout, messages, "connection", []string{"default", connectorID}); err != nil {
		return renderError(messages, lang, err, clitext.ConnectorDefaultNotSet, clitext.Params{clitext.ParamID: connectorID})
	}
	return nil
}

func connectInstance(ctx context.Context, messages *clitext.Messages, lang i18n.Language, service connectors.Service, request connectorAdd, instance connectors.Instance, commit connectors.Commit) error {
	if request.kind.SignIn == connector.SignInOAuth {
		return connectOAuth(ctx, messages, lang, service, instance, commit)
	}
	secrets, err := askSecrets(messages, lang, request)
	if err != nil {
		return err
	}
	if request.kind.SignIn != connector.SignInInteractive {
		return commit(func() error { return service.Add(ctx, instance, secrets) })
	}
	run := connector.SignInRun{
		Secrets:  secrets,
		Terminal: connector.SignInTerminal{In: os.Stdin, Out: os.Stdout, Err: os.Stderr},
		Text:     messages.External(lang),
	}
	return service.SignInRecorded(ctx, instance, run, commit)
}

func connectOAuth(ctx context.Context, messages *clitext.Messages, lang i18n.Language, service connectors.Service, instance connectors.Instance, commit connectors.Commit) error {
	translator := messages.For(lang)
	var showErr error
	show := func(link string) {
		showErr = writeText(os.Stderr, translator, clitext.ConnectorOAuthLink, clitext.Params{clitext.ParamLink: link})
		openBrowser(ctx, link)
	}
	pages := connectors.OAuthPages{Success: translator.Text(clitext.ConnectorOAuthPageSuccess, nil), Failure: translator.Text(clitext.ConnectorOAuthPageFailure, nil)}
	err := service.ConnectOAuth(ctx, instance, show, pages, commit)
	if key, known := connectors.SignInFailureKey(err); known {
		return renderError(messages, lang, err, key, nil)
	}
	return errors.Join(err, showErr)
}

func askSecrets(messages *clitext.Messages, lang i18n.Language, request connectorAdd) (map[string]connector.Secret, error) {
	secrets := make(map[string]connector.Secret)
	interactive := request.kind.SignIn == connector.SignInInteractive
	for _, setting := range request.kind.Settings {
		if !setting.Secret || (interactive && !setting.SignInOnly) {
			continue
		}
		value, err := askSecret(messages, lang, setting, request.envs[setting.Key])
		if err != nil {
			return nil, err
		}
		if value == "" {
			continue
		}
		secret, err := connector.NewSecret(value)
		if err != nil {
			return nil, err
		}
		secrets[setting.Key] = secret
	}
	return secrets, nil
}

func askSecret(messages *clitext.Messages, lang i18n.Language, setting connector.Setting, envName string) (string, error) {
	if envName != "" {
		if value := strings.TrimSpace(os.Getenv(envName)); value != "" {
			return value, nil
		}
		return "", renderError(messages, lang, errConnectorSecret, clitext.ConnectorSecretMissing, clitext.Params{clitext.ParamName: envName})
	}
	translator := messages.For(lang)
	prompt := translator.Text(clitext.ConnectorPrompt, clitext.Params{clitext.ParamHelp: translator.Text(clitext.ExternalKey(setting.Help), nil)})
	secret, typed, err := typedWithoutEcho(prompt)
	if err != nil {
		return "", err
	}
	if setting.Required && (!typed || secret == "") {
		return "", renderError(messages, lang, errConnectorSecret, clitext.ConnectorSecretMissing, clitext.Params{clitext.ParamName: "--" + connectorcmd.SecretEnvParam(setting.Key)})
	}
	return secret, nil
}

func typedWithoutEcho(prompt string) (string, bool, error) {
	stdin := int(os.Stdin.Fd())
	if !term.IsTerminal(stdin) {
		return "", false, nil
	}
	if err := emitf(os.Stderr, "%s", prompt); err != nil {
		return "", false, err
	}
	typed, readErr := term.ReadPassword(stdin)
	if err := errors.Join(readErr, emitf(os.Stderr, "\n")); err != nil {
		return "", false, err
	}
	return strings.TrimSpace(string(typed)), true, nil
}
