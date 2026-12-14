package main

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const (
	connectVerb       = "connect"
	connectSubStatus  = "status"
	connectSubLogout  = "logout"
	connectArgHost    = "--host"
	connectArgFolders = "--folders"
)

var errConnectUsage = errors.New("connect usage")

type connectOptions struct {
	host    contracts.ForgeHost
	folders []string
}

func runConnect(ctx context.Context, messages *clitext.Messages, args []string) error {
	lang := config.ClientLanguage()
	if len(args) == 0 {
		return connectUsage(messages, lang)
	}
	return dispatchConnect(ctx, messages, lang, host.TerminalSignIns(), args, os.Stdout)
}

func dispatchConnect(ctx context.Context, messages *clitext.Messages, lang i18n.Language, signIns []host.SignInConnections, args []string, output io.Writer) error {
	if args[0] == connectSubStatus {
		if len(args) != 1 {
			return connectUsage(messages, lang)
		}
		return connectStatus(ctx, messages, lang, signIns, output)
	}
	sign, err := pickSignIn(signIns, args[0])
	if err != nil {
		return renderError(messages, lang, err, clitext.ConnectFailed, clitext.Params{clitext.ParamHost: args[0], clitext.ParamErr: termpaint.Escape(err.Error()).String()})
	}
	if len(args) > 1 && args[1] == connectSubLogout {
		opts, parseErr := parseConnectArgs(messages, lang, sign, args[2:])
		if parseErr != nil {
			return parseErr
		}
		if len(opts.folders) > 0 {
			return connectUsage(messages, lang)
		}
		return connectLogout(ctx, messages, lang, sign, opts.host, output)
	}
	opts, err := parseConnectArgs(messages, lang, sign, args[1:])
	if err != nil {
		return err
	}
	return connectSignIn(ctx, messages, lang, sign, opts, output)
}

func pickSignIn(signIns []host.SignInConnections, family string) (host.SignInConnections, error) {
	for index := range signIns {
		if signIns[index].Family() == family {
			return signIns[index], nil
		}
	}
	return host.SignInConnections{}, host.ErrSignInConnectorMissing
}

func signInFamilies(signIns []host.SignInConnections) string {
	families := make([]string, 0, len(signIns))
	for index := range signIns {
		families = append(families, signIns[index].Family())
	}
	if len(families) == 0 {
		return forgeport.Name()
	}
	return strings.Join(families, "|")
}

func connectUsage(messages *clitext.Messages, lang i18n.Language) error {
	text, err := messages.Text(lang, clitext.ConnectUsage, clitext.Params{clitext.ParamForge: signInFamilies(host.TerminalSignIns())})
	if err != nil {
		return err
	}
	if err := writeCLIText(os.Stderr, text); err != nil {
		return err
	}
	return exitStatusError{code: exitUsage}
}

func defaultConnectOptions(sign host.SignInConnections) (connectOptions, error) {
	parsed, err := sign.DefaultHost()
	return connectOptions{host: parsed}, err
}

func parseConnectArgs(messages *clitext.Messages, lang i18n.Language, sign host.SignInConnections, args []string) (connectOptions, error) {
	opts, err := defaultConnectOptions(sign)
	if err != nil {
		return opts, err
	}
	for index := 0; index < len(args); index++ {
		last, err := applyConnectArg(messages, lang, &opts, args, index)
		if err != nil {
			return opts, err
		}
		index = last
	}
	return opts, nil
}

func applyConnectArg(messages *clitext.Messages, lang i18n.Language, opts *connectOptions, args []string, index int) (int, error) {
	name, value, inline := strings.Cut(args[index], "=")
	if name != connectArgHost && name != connectArgFolders {
		return index, connectUsage(messages, lang)
	}
	if !inline {
		if index+1 >= len(args) {
			return index, renderError(messages, lang, errConnectUsage, clitext.FlagNeedsValue, clitext.Params{clitext.ParamCommand: connectVerb, clitext.ParamName: strings.TrimPrefix(name, "--")})
		}
		value = args[index+1]
		index++
	}
	if name == connectArgFolders {
		folders, err := connectors.ParseFolders(value)
		if err != nil {
			return index, err
		}
		opts.folders = folders
		return index, nil
	}
	parsed, parseErr := contracts.ParseForgeHost(value)
	if parseErr != nil {
		return index, renderError(messages, lang, parseErr, clitext.ConnectHostInvalid, clitext.Params{clitext.ParamErr: termpaint.Escape(parseErr.Error()).String()})
	}
	opts.host = parsed
	return index, nil
}

func connectSignIn(ctx context.Context, messages *clitext.Messages, lang i18n.Language, sign host.SignInConnections, opts connectOptions, output io.Writer) error {
	translator := messages.For(lang)
	var showErr error
	run := contracts.SignInRun{
		Link: func(_, note string) {
			if showErr == nil {
				showErr = emitf(output, "%s\n", note)
			}
		},
		Text: func(key string, params map[string]any) string { return translator.Text(clitext.Key(key), params) },
	}
	if err := sign.Connect(ctx, opts.host, opts.folders, run); err != nil {
		return connectFailure(messages, lang, opts.host, err)
	}
	if showErr != nil {
		return showErr
	}
	return writeText(output, translator, clitext.ConnectDone, clitext.Params{clitext.ParamHost: opts.host.String()})
}

func connectFailure(messages *clitext.Messages, lang i18n.Language, forgeHost contracts.ForgeHost, cause error) error {
	return renderError(messages, lang, cause, clitext.ConnectFailed, clitext.Params{clitext.ParamHost: forgeHost.String(), clitext.ParamErr: termpaint.Escape(cause.Error()).String()})
}

func connectStatus(ctx context.Context, messages *clitext.Messages, lang i18n.Language, signIns []host.SignInConnections, output io.Writer) error {
	translator := messages.For(lang)
	var connections []connectors.ForgeConnection
	for index := range signIns {
		found, err := signIns[index].Connections(ctx)
		if err != nil {
			return renderError(messages, lang, err, clitext.ConnectFailed, clitext.Params{clitext.ParamHost: defaultHostText(signIns[index]), clitext.ParamErr: termpaint.Escape(err.Error()).String()})
		}
		connections = append(connections, found...)
	}
	if len(connections) == 0 {
		for index := range signIns {
			if err := writeText(output, translator, clitext.ConnectNone, clitext.Params{clitext.ParamName: signIns[index].Family()}); err != nil {
				return err
			}
		}
	}
	for _, connection := range connections {
		if err := writeStatusLine(ctx, translator, connection, output); err != nil {
			return err
		}
	}
	for index := range signIns {
		if err := writeSignInPages(translator, signIns[index], output); err != nil {
			return err
		}
	}
	return nil
}

func writeSignInPages(translator *clitext.Translator, sign host.SignInConnections, output io.Writer) error {
	pages := sign.Pages()
	if pages.Install != "" {
		if err := writeText(output, translator, clitext.ConnectInstallLine, clitext.Params{clitext.ParamURL: pages.Install}); err != nil {
			return err
		}
	}
	if pages.Revoke == "" {
		return nil
	}
	return writeText(output, translator, clitext.ConnectRevokeLine, clitext.Params{clitext.ParamURL: pages.Revoke})
}

func defaultHostText(sign host.SignInConnections) string {
	forgeHost, err := sign.DefaultHost()
	if err != nil {
		return ""
	}
	return forgeHost.String()
}

func writeStatusLine(ctx context.Context, translator *clitext.Translator, connection connectors.ForgeConnection, output io.Writer) error {
	source := translator.Text(clitext.ConnectSourceNone, nil)
	access := translator.Text(clitext.ConnectAccessMissing, nil)
	if token, err := connection.Credentials.Token(ctx, connection.Host); err == nil {
		source = token.Source().String()
		access = translator.Text(clitext.ConnectAccessValid, nil)
	}
	if err := translator.Err(); err != nil {
		return err
	}
	line, err := translator.Render(clitext.ConnectStatusLine, clitext.Printable(clitext.Params{
		clitext.ParamHost:   connection.Host.String(),
		clitext.ParamName:   connection.Name,
		clitext.ParamSource: source,
		clitext.ParamAccess: access,
	}))
	if err != nil {
		return err
	}
	return emitf(output, "%s\n", line)
}

func connectLogout(ctx context.Context, messages *clitext.Messages, lang i18n.Language, sign host.SignInConnections, forgeHost contracts.ForgeHost, output io.Writer) error {
	translator := messages.For(lang)
	params := clitext.Params{clitext.ParamHost: forgeHost.String()}
	found, outcome, err := sign.Disconnect(ctx, forgeHost)
	if err != nil {
		return connectFailure(messages, lang, forgeHost, err)
	}
	if !found {
		return writeText(output, translator, clitext.ConnectLogoutNothing, params)
	}
	if err := writeText(output, translator, clitext.ConnectLogoutDone, params); err != nil {
		return err
	}
	if outcome == connectors.RevocationConfirmed {
		return nil
	}
	return writeText(output, translator, clitext.ConnectLogoutRevoke, clitext.Params{clitext.ParamURL: sign.Pages().Revoke})
}
