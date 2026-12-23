package main

import (
	"context"
	"os"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
)

func proxyTerminal(layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, path []string) (host.TerminalRun, bool) {
	if len(path) != 2 || path[0] != host.ProxyVerb {
		return nil, false
	}
	channel, err := host.ParseProxyChannel(path[1])
	if err != nil {
		return nil, false
	}
	return func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		lang := clitext.ClientLanguage()
		return contracts.Result{}, hostMessages.Localize(messages, lang, host.RunProxy(ctx, layout, host.DefaultStatePath(), configuredInstanceID(), channel, os.Stdin, os.Stdout))
	}, true
}
