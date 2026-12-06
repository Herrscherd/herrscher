package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/term"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/host"
)

const (
	connectorSubAdd = "add"
	envFlagSuffix   = "-env"
	flagPrefix      = "--"
)

var (
	errConnectorUsage   = errors.New("connector add usage")
	errConnectorSecret  = errors.New("no secret given")
	errConnectorSetting = errors.New("a setting is missing or unsafe")
)

type connectorAdd struct {
	name        contracts.ConnectorName
	kind        contracts.ConnectorKind
	folders     []string
	access      connectors.Access
	settings    map[string]string
	envs        map[string]string
	makeDefault bool
}

func terminalConnector(family string) (*contracts.Connector, bool) {
	for _, connector := range host.TerminalConnectors() {
		if connector.Family() == family {
			return connector, true
		}
	}
	return nil, false
}

func runConnector(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, connector *contracts.Connector, args []string) error {
	inSession := os.Getenv(host.SessionCommandSocketVar) != ""
	if len(args) > 0 && args[0] == connectorSubAdd && !inSession {
		return runConnectorAdd(ctx, layout, messages, hostMessages, connector, args[1:])
	}
	if !inSession {
		args = absoluteLocalPaths(args, localParams(connector))
	}
	return runForwarded(ctx, layout, messages, hostMessages, connector.Family(), args)
}

func localParams(connector *contracts.Connector) []string {
	var flags []string
	for _, spec := range connector.Operations() {
		for _, param := range spec.Params {
			if param.Role == contracts.ParamLocalSource || param.Role == contracts.ParamLocalSink {
				flags = append(flags, flagPrefix+param.Name)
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

func connectorUsage(messages *clitext.Messages, lang i18n.Language, connector *contracts.Connector) error {
	var kinds []string
	var lines strings.Builder
	declared := connector.Kinds()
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
				words = append(words, "["+flagPrefix+setting.Key+envFlagSuffix+" VAR]")
			case setting.Required:
				words = append(words, flagPrefix+setting.Key, "<"+setting.Key+">")
			default:
				words = append(words, "["+flagPrefix+setting.Key+" <"+setting.Key+">]")
			}
		}
		lines.WriteString(strings.Join(words, " ") + "\n")
	}
	params := clitext.Params{clitext.ParamFamily: connector.Family(), clitext.ParamKind: strings.Join(kinds, "|"), clitext.ParamUsage: lines.String()}
	return renderError(messages, lang, errConnectorUsage, clitext.ConnectorUsage, params)
}

func settingKeys(connector *contracts.Connector) []contracts.ConnectorSetting {
	var settings []contracts.ConnectorSetting
	kinds := connector.Kinds()
	for index := range kinds {
		for _, setting := range kinds[index].Settings {
			if !slices.ContainsFunc(settings, func(known contracts.ConnectorSetting) bool {
				return known.Key == setting.Key && known.Secret == setting.Secret
			}) {
				settings = append(settings, setting)
			}
		}
	}
	return settings
}

func parseConnectorAdd(messages *clitext.Messages, lang i18n.Language, connector *contracts.Connector, args []string) (connectorAdd, error) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return connectorAdd{}, connectorUsage(messages, lang, connector)
	}
	flags := flag.NewFlagSet(connector.Family()+" "+connectorSubAdd, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	kind := flags.String("kind", "", "")
	folders := flags.String("folders", "", "")
	agents := flags.String("agents", "none", "")
	makeDefault := flags.Bool("default", false, "")
	values := make(map[string]*string)
	for _, setting := range settingKeys(connector) {
		name := setting.Key
		if setting.Secret {
			name += envFlagSuffix
		}
		if flags.Lookup(name) == nil {
			values[name] = flags.String(name, "", "")
		}
	}
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() > 0 {
		return connectorAdd{}, connectorUsage(messages, lang, connector)
	}
	request := connectorAdd{settings: make(map[string]string), envs: make(map[string]string), makeDefault: *makeDefault}
	var err error
	if request.name, err = contracts.ParseConnectorName(args[0]); err != nil {
		return connectorAdd{}, err
	}
	kinds := connector.Kinds()
	index := slices.IndexFunc(kinds, func(declared contracts.ConnectorKind) bool { return declared.Name == *kind })
	if index < 0 {
		return connectorAdd{}, connectorUsage(messages, lang, connector)
	}
	request.kind = kinds[index]
	if request.access, err = connectors.ParseAccess(*agents); err != nil {
		return connectorAdd{}, err
	}
	if request.folders, err = connectors.ParseFolders(*folders); err != nil {
		return connectorAdd{}, err
	}
	if err := request.takeSettings(messages, lang, connector.Family(), values); err != nil {
		return connectorAdd{}, err
	}
	return request, nil
}

func (r *connectorAdd) takeSettings(messages *clitext.Messages, lang i18n.Language, family string, values map[string]*string) error {
	for _, setting := range r.kind.Settings {
		if setting.Secret {
			if named := values[setting.Key+envFlagSuffix]; named != nil && *named != "" {
				r.envs[setting.Key] = *named
			}
			continue
		}
		value := ""
		if given := values[setting.Key]; given != nil {
			value = strings.TrimSpace(*given)
		}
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

func runConnectorAdd(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, connector *contracts.Connector, args []string) error {
	lang := clitext.ClientLanguage()
	request, err := parseConnectorAdd(messages, lang, connector, args)
	if err != nil {
		return err
	}
	service := host.ConnectorTerminalService(host.DefaultStatePath(), connector)
	instance := request.instance()
	err = host.ConnectorTerminalAdd(ctx, hostMessages, host.DefaultStatePath(), connector, request.name, func(commit host.ConnectorTerminalWrite) error {
		return connectInstance(ctx, messages, lang, service, request, instance, commit)
	})
	if err != nil {
		return err
	}
	params := clitext.Params{clitext.ParamInstance: instance.Name, clitext.ParamKind: instance.Kind, clitext.ParamAccess: instance.Default.String(), clitext.ParamFamily: connector.Family()}
	if err := writeText(os.Stdout, messages.For(lang), clitext.ConnectorAdded, params); err != nil {
		return err
	}
	if !request.makeDefault {
		return nil
	}
	connectorID := connector.Family() + ":" + instance.Name
	if err := runForwarded(ctx, layout, messages, hostMessages, "connection", []string{"default", connectorID}); err != nil {
		return renderError(messages, lang, err, clitext.ConnectorDefaultNotSet, clitext.Params{clitext.ParamID: connectorID})
	}
	return nil
}

func connectInstance(ctx context.Context, messages *clitext.Messages, lang i18n.Language, service connectors.Service, request connectorAdd, instance connectors.Instance, commit host.ConnectorTerminalWrite) error {
	if request.kind.SignIn == contracts.SignInOAuth {
		return connectOAuth(ctx, messages, lang, service, instance, commit)
	}
	secrets, err := askSecrets(messages, lang, request)
	if err != nil {
		return err
	}
	if request.kind.SignIn != contracts.SignInInteractive {
		return commit(func() error { return service.Add(ctx, instance, secrets) })
	}
	translator := messages.For(lang)
	run := contracts.SignInRun{
		Secrets:  secrets,
		Terminal: contracts.SignInTerminal{In: os.Stdin, Out: os.Stdout, Err: os.Stderr},
		Text:     func(key string, params map[string]any) string { return translator.Text(clitext.Key(key), params) },
	}
	stored, err := service.SignIn(ctx, instance, run)
	if err != nil {
		return err
	}
	return commit(func() error { return service.Add(ctx, instance, stored) })
}

func connectOAuth(ctx context.Context, messages *clitext.Messages, lang i18n.Language, service connectors.Service, instance connectors.Instance, commit host.ConnectorTerminalWrite) error {
	translator := messages.For(lang)
	var showErr error
	show := func(link string) {
		showErr = writeText(os.Stderr, translator, clitext.ConnectorOAuthLink, clitext.Params{clitext.ParamLink: link})
		openBrowser(ctx, link)
	}
	pages := connectors.OAuthPages{Success: translator.Text(clitext.ConnectorOAuthPageSuccess, nil), Failure: translator.Text(clitext.ConnectorOAuthPageFailure, nil)}
	err := service.ConnectOAuthGuarded(ctx, instance, show, pages, commit)
	if key, known := host.OAuthSignInKey(err); known {
		return renderError(messages, lang, err, key, nil)
	}
	return errors.Join(err, showErr)
}

func askSecrets(messages *clitext.Messages, lang i18n.Language, request connectorAdd) (map[string]contracts.ConnectorSecret, error) {
	secrets := make(map[string]contracts.ConnectorSecret)
	interactive := request.kind.SignIn == contracts.SignInInteractive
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
		secret, err := contracts.NewConnectorSecret(value)
		if err != nil {
			return nil, err
		}
		secrets[setting.Key] = secret
	}
	return secrets, nil
}

func askSecret(messages *clitext.Messages, lang i18n.Language, setting contracts.ConnectorSetting, envName string) (string, error) {
	if envName != "" {
		if value := strings.TrimSpace(os.Getenv(envName)); value != "" {
			return value, nil
		}
		return "", renderError(messages, lang, errConnectorSecret, clitext.ConnectorSecretMissing, clitext.Params{clitext.ParamName: envName})
	}
	translator := messages.For(lang)
	prompt := translator.Text(clitext.ConnectorPrompt, clitext.Params{clitext.ParamHelp: translator.Text(clitext.Key(setting.Help), nil)})
	secret, typed, err := typedWithoutEcho(prompt)
	if err != nil {
		return "", err
	}
	if setting.Required && (!typed || secret == "") {
		return "", renderError(messages, lang, errConnectorSecret, clitext.ConnectorSecretMissing, clitext.Params{clitext.ParamName: flagPrefix + setting.Key + envFlagSuffix})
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
