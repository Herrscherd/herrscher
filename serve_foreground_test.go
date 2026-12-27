package main

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/host"
)

type closingTalker struct {
	talker

	err error
}

func (c *closingTalker) Close(context.Context) error {
	return c.err
}

func TestBindingKeepsTheRawGatewayAsItsCloser(t *testing.T) {
	gateway := &closingTalker{}

	gws, closers, commands := bindGateways([]host.Deps{{Gateway: gateway}})
	if len(commands.Refused) != 0 {
		t.Fatalf("bind: %v", commands.Refused)
	}
	if _, ok := gws[0].Gateway.(contracts.GatewayCloser); ok {
		t.Fatal("the degraded gateway is expected to hide Close; the test proves nothing otherwise")
	}
	if len(closers) != 1 || closers[0] != contracts.Gateway(gateway) {
		t.Fatalf("the closers must hold the raw gateway, got %v", closers)
	}
}
