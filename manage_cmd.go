package main

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/manage"
)

func manageTerminalRuns(messages *clitext.Messages, hostMessages *clitext.Messages) host.TerminalRuns {
	return host.TerminalRuns{
		host.TerminalKey("setup", "run"): exitRun(func(ctx context.Context, input contracts.Input) int {
			return manage.SetupRun(ctx, messages, hostMessages, input)
		}),
		host.TerminalKey("setup", "check"): func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			res, code := manage.SetupCheck(ctx, messages, hostMessages, input)
			return res, exitCodeError(code)
		},
		host.TerminalKey("setup", "screen"): exitRun(func(ctx context.Context, input contracts.Input) int {
			return manage.SetupScreen(ctx, messages, input.Rest)
		}),
		host.TerminalKey("plugin", "list"):  pluginRun(messages, "list"),
		host.TerminalKey("plugin", "add"):   pluginRun(messages, "add"),
		host.TerminalKey("plugin", "rm"):    pluginRun(messages, "remove"),
		host.TerminalKey("plugin", "pin"):   pluginRun(messages, "pin"),
		host.TerminalKey("plugin", "unpin"): pluginRun(messages, "unpin"),
	}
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
