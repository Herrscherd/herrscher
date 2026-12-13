package main

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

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

	gws, closers, _, err := bindGateways(testMessages(), []host.Deps{{Gateway: gateway}}, i18n.English)
	if err != nil {
		t.Fatalf("bind: %v", err)
	}
	if _, ok := gws[0].Gateway.(contracts.GatewayCloser); ok {
		t.Fatal("the degraded gateway is expected to hide Close; the test proves nothing otherwise")
	}
	if len(closers) != 1 || closers[0] != contracts.Gateway(gateway) {
		t.Fatalf("the closers must hold the raw gateway, got %v", closers)
	}
}
