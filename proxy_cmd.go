package main

import (
	"context"
	"os"

	"github.com/Herrscherd/herrscher/core/terminalcmd"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonproxy"
	"github.com/Herrscherd/herrscher/core/host"
)

func proxyTerminalRun(layout host.RuntimeLayout, messages *clitext.Messages, channel daemonproxy.Channel) terminalcmd.Run {
	return func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, host.LocalizeError(messages, clitext.ClientLanguage(), relayDaemonSocket(ctx, layout, channel))
	}
}

func relayDaemonSocket(ctx context.Context, layout host.RuntimeLayout, channel daemonproxy.Channel) error {
	instance, err := host.ServedInstanceID(host.DefaultStatePath(), configuredInstanceID())
	if err != nil {
		return err
	}
	return daemonproxy.Run(ctx, layout, instance, channel, os.Stdin, os.Stdout)
}
