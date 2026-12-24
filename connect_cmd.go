package main

import (
	"context"
	"io"
	"os"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const (
	connectVerb      = "connect"
	connectSubLogin  = "login"
	connectSubLogout = "logout"
	connectSubStatus = "status"
)

type connectOptions struct {
	host    contracts.ForgeHost
	folders []string
}

func connectTerminalRun(messages *clitext.Messages, verb, sub string) host.TerminalRun {
	path := []string{verb, sub}
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, connectRun(ctx, messages, clitext.ClientLanguage(), host.TerminalSignIns(messages), path, input, os.Stdout)
	}
}

func connectRun(ctx context.Context, messages *clitext.Messages, lang i18n.Language, signIns []host.SignInConnections, path []string, input contracts.Input, output io.Writer) error {
	switch path[1] {
	case connectSubStatus:
		return connectStatus(ctx, messages, lang, signIns, output)
	case connectSubLogin:
		return connectLoginCmd(ctx, messages, lang, signIns, input, output)
	case connectSubLogout:
		return connectLogoutCmd(ctx, messages, lang, signIns, input, output)
	}
	return connectUsage(messages, lang)
}

func connectLoginCmd(ctx context.Context, messages *clitext.Messages, lang i18n.Language, signIns []host.SignInConnections, input contracts.Input, output io.Writer) error {
	sign, err := connectProviderOf(messages, lang, signIns, input)
	if err != nil {
		return err
	}
	forgeHost, err := connectHostOf(messages, lang, sign, input)
	if err != nil {
		return err
	}
	folders, err := connectFoldersOf(input)
	if err != nil {
		return err
	}
	return connectSignIn(ctx, messages, lang, sign, connectOptions{host: forgeHost, folders: folders}, output)
}

func connectLogoutCmd(ctx context.Context, messages *clitext.Messages, lang i18n.Language, signIns []host.SignInConnections, input contracts.Input, output io.Writer) error {
	sign, err := connectProviderOf(messages, lang, signIns, input)
	if err != nil {
		return err
	}
	forgeHost, err := connectHostOf(messages, lang, sign, input)
	if err != nil {
		return err
	}
	return connectLogout(ctx, messages, lang, sign, forgeHost, output)
}

func connectProviderOf(messages *clitext.Messages, lang i18n.Language, signIns []host.SignInConnections, input contracts.Input) (host.SignInConnections, error) {
	if len(input.Rest) != 1 {
		return host.SignInConnections{}, connectUsage(messages, lang)
	}
	sign, err := pickSignIn(signIns, input.Rest[0])
	if err != nil {
		return host.SignInConnections{}, renderCaused(messages, lang, escapedError{err}, clitext.ConnectFailed, clitext.Params{clitext.ParamHost: input.Rest[0]})
	}
	return sign, nil
}

func connectHostOf(messages *clitext.Messages, lang i18n.Language, sign host.SignInConnections, input contracts.Input) (contracts.ForgeHost, error) {
	value, given := input.Args[host.ConnectHostParam]
	if !given {
		return sign.DefaultHost()
	}
	parsed, err := contracts.ParseForgeHost(value)
	if err != nil {
		return contracts.ForgeHost{}, renderCaused(messages, lang, escapedError{err}, clitext.ConnectHostInvalid, nil)
	}
	return parsed, nil
}

func connectFoldersOf(input contracts.Input) ([]string, error) {
	value, given := input.Args[host.ConnectFoldersParam]
	if !given {
		return nil, nil
	}
	return connectors.ParseFolders(value)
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
	return clitext.Pipes(families)
}

func connectUsage(messages *clitext.Messages, lang i18n.Language) error {
	text, err := messages.Text(lang, clitext.ConnectUsage, clitext.Params{clitext.ParamForge: signInFamilies(host.TerminalSignIns(messages))})
	if err != nil {
		return err
	}
	if err := writeCLIText(os.Stderr, text); err != nil {
		return err
	}
	return exitStatusError{code: exitUsage}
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
		Text: func(key string, params map[string]any) string {
			return translator.Text(clitext.ExternalKey(key), params)
		},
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
	return renderCaused(messages, lang, escapedError{cause}, clitext.ConnectFailed, clitext.Params{clitext.ParamHost: forgeHost.String()})
}

func connectStatus(ctx context.Context, messages *clitext.Messages, lang i18n.Language, signIns []host.SignInConnections, output io.Writer) error {
	translator := messages.For(lang)
	var connections []connectors.ForgeConnection
	for index := range signIns {
		found, err := signIns[index].Connections(ctx)
		if err != nil {
			return renderCaused(messages, lang, escapedError{err}, clitext.ConnectFailed, clitext.Params{clitext.ParamHost: defaultHostText(signIns[index])})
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

type escapedError struct {
	err error
}

func (e escapedError) Error() string {
	return termpaint.Escape(e.err.Error()).String()
}

func (e escapedError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	text, _ := messages.ErrorText(lang, e.err)
	return termpaint.Escape(text).String()
}

func (e escapedError) Unwrap() error {
	return e.err
}
