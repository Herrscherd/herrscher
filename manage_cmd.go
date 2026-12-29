package main

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/terminalcmd"
	"github.com/Herrscherd/herrscher/manage"
)

func manageTerminalRuns(messages *clitext.Messages) terminalcmd.Runs {
	return terminalcmd.Runs{
		terminalcmd.Key("setup", "run"): exitRun(func(ctx context.Context, input command.Input) int {
			return manage.SetupRun(ctx, messages, input)
		}),
		terminalcmd.Key("setup", "check"): func(ctx context.Context, input command.Input) (contracts.Result, error) {
			res, code := manage.SetupCheck(ctx, messages, input)
			return res, exitCodeError(code)
		},
		terminalcmd.Key("setup", "screen"): exitRun(func(ctx context.Context, input command.Input) int {
			return manage.SetupScreen(ctx, messages, input.Rest)
		}),
		terminalcmd.Key("plugin", "list"):  pluginRun(messages, "list"),
		terminalcmd.Key("plugin", "add"):   pluginRun(messages, "add"),
		terminalcmd.Key("plugin", "rm"):    pluginRun(messages, "remove"),
		terminalcmd.Key("plugin", "pin"):   pluginRun(messages, "pin"),
		terminalcmd.Key("plugin", "unpin"): pluginRun(messages, "unpin"),
	}
}

func pluginRun(messages *clitext.Messages, sub string) terminalcmd.Run {
	return exitRun(func(ctx context.Context, input command.Input) int {
		return manage.PluginRun(ctx, messages, sub, input)
	})
}

func exitRun(run func(context.Context, command.Input) int) terminalcmd.Run {
	return func(ctx context.Context, input command.Input) (contracts.Result, error) {
		return contracts.Result{}, exitCodeError(run(ctx, input))
	}
}
