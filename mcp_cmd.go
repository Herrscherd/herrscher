package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/selftools"
)

const (
	mcpVerb              = "mcp"
	mcpWeightSubcommand  = "weight"
	mcpHeaderSubcommand  = "header"
	mcpRelaySubcommand   = "relay"
	selfToolsScope       = "SELF_TOOLS_EXPOSE"
	selfToolsCallTimeout = host.SelfToolsCallWait
	mcpRelayArgCount     = 2
)

var (
	errNoDaemon        = errors.New("herrscher: no daemon answers on the command socket of this session")
	errNoSessionSocket = errors.New("herrscher mcp: no session command socket (" + host.SessionCommandSocketVar + "): the self tools run inside a session, never on the operator's socket")
)

type sessionDaemon struct {
	layout       host.RuntimeLayout
	messages     *clitext.Messages
	hostMessages *host.Messages
}

func (d sessionDaemon) Dispatch(ctx context.Context, argv []string) (string, error) {
	out, handled, err := forwardWithin(ctx, selfToolsCallTimeout, d.layout, d.hostMessages, argv)
	if !handled {
		return "", errNoDaemon
	}
	if err != nil {
		return "", d.hostMessages.Localize(d.messages, config.ClientLanguage(), err)
	}
	return out, nil
}

func runMCP(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string) error {
	if len(args) > 0 && args[0] == mcpWeightSubcommand {
		return runMCPWeight(ctx, layout, messages, hostMessages, args)
	}
	if len(args) > 0 && args[0] == mcpHeaderSubcommand {
		return runMCPHeader(ctx, layout, messages, hostMessages, args[1:])
	}
	if len(args) > 0 && args[0] == mcpRelaySubcommand {
		return runMCPRelay(ctx, layout, messages, hostMessages, args[1:])
	}
	lang := config.ClientLanguage()
	if len(args) > 0 {
		return renderError(messages, lang, errUnknownArgument, clitext.FlagUnknown, clitext.Params{clitext.ParamCommand: mcpVerb, clitext.ParamName: args[0]})
	}
	if strings.TrimSpace(os.Getenv(host.SessionCommandSocketVar)) == "" {
		return errNoSessionSocket
	}
	exposure := chosenExposure()
	server := selftools.NewServer(sessionDaemon{layout: layout, messages: messages, hostMessages: hostMessages}, herrscherVersion(), exposure)
	return server.Serve(ctx, os.Stdin, os.Stdout)
}

var errMCPHeaderName = errors.New("herrscher mcp header: name the OAuth MCP server whose headers are wanted")

func runMCPHeader(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string) error {
	if len(args) != 1 {
		return errMCPHeaderName
	}
	if err := host.RunMCPHeader(ctx, layout, hostMessages, os.Stdout, args[0]); err != nil {
		return hostMessages.Localize(messages, config.ClientLanguage(), err)
	}
	return nil
}

var errMCPRelayArgs = errors.New("herrscher mcp relay: name the OAuth MCP server and give its upstream URL")

func runMCPRelay(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string) error {
	if len(args) != mcpRelayArgCount {
		return renderError(messages, config.ClientLanguage(), errMCPRelayArgs, clitext.MCPErrRelayArgs, clitext.Params{})
	}
	if err := host.RunMCPRelay(ctx, layout, hostMessages, os.Stdin, os.Stdout, args[0], args[1]); err != nil {
		return hostMessages.Localize(messages, config.ClientLanguage(), err)
	}
	return nil
}

func chosenExposure() selftools.Exposure {
	asked := envx.Get(selfToolsScope)
	exposure, err := selftools.ParseExposure(asked)
	if err != nil {
		slog.Warn("self tools: unknown exposure, serving the core set", "err", err)
	}
	return exposure
}
