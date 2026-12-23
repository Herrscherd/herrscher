package main

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/manage"
)

func manageTerminal(messages *clitext.Messages, hostMessages *host.Messages, path []string) (host.TerminalRun, bool) {
	switch strings.Join(path, " ") {
	case "setup run":
		return exitRun(func(ctx context.Context, input contracts.Input) int {
			return manage.SetupRun(ctx, messages, hostMessages, input)
		}), true
	case "setup check":
		return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			res, code := manage.SetupCheck(ctx, messages, hostMessages, input)
			return res, exitCodeError(code)
		}, true
	case "setup screen":
		return exitRun(func(ctx context.Context, input contracts.Input) int {
			return manage.SetupScreen(ctx, messages, input.Rest)
		}), true
	case "plugin list":
		return pluginRun(messages, "list"), true
	case "plugin add":
		return pluginRun(messages, "add"), true
	case "plugin rm":
		return pluginRun(messages, "remove"), true
	case "plugin pin":
		return pluginRun(messages, "pin"), true
	case "plugin unpin":
		return pluginRun(messages, "unpin"), true
	}
	return nil, false
}

func pluginRun(messages *clitext.Messages, sub string) host.TerminalRun {
	return exitRun(func(ctx context.Context, input contracts.Input) int {
		return manage.PluginRun(ctx, messages, sub, input)
	})
}

func exitRun(run func(context.Context, contracts.Input) int) host.TerminalRun {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, exitCodeError(run(ctx, input))
	}
}
