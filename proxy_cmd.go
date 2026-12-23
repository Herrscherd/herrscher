package main

import (
	"context"
	"os"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
)

func proxyTerminalRun(layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, channel host.ProxyChannel) host.TerminalRun {
	return func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		lang := clitext.ClientLanguage()
		return contracts.Result{}, hostMessages.Localize(messages, lang, host.RunProxy(ctx, layout, host.DefaultStatePath(), configuredInstanceID(), channel, os.Stdin, os.Stdout))
	}
}
