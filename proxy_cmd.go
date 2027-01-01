package main

import (
	"context"
	"os"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonclient"
	"github.com/Herrscherd/herrscher/core/daemonproxy"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/core/terminalcmd"
)

func proxyTerminalRun(layout host.RuntimeLayout, messages *clitext.Messages, channel daemonproxy.Channel) terminalcmd.Run {
	return func(ctx context.Context, _ command.Input) (contracts.Result, error) {
		return contracts.Result{}, errortext.Localize(messages, clitext.ClientLanguage(), relayDaemonSocket(ctx, layout, channel))
	}
}

func relayDaemonSocket(ctx context.Context, layout host.RuntimeLayout, channel daemonproxy.Channel) error {
	instance, err := daemonclient.ServedInstance(statedir.DefaultStatePath(), configuredInstanceID())
	if err != nil {
		return err
	}
	return daemonproxy.Run(ctx, layout, instance, channel, os.Stdin, os.Stdout)
}
