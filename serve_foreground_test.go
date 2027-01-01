package main

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/gateway"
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
	chatGateway := &closingTalker{}

	gws, closers, commands := bindGateways([]host.Deps{{Gateway: chatGateway}})
	if len(commands.Refused) != 0 {
		t.Fatalf("bind: %v", commands.Refused)
	}
	if _, ok := gws[0].Gateway.(gateway.Closer); ok {
		t.Fatal("the degraded gateway is expected to hide Close; the test proves nothing otherwise")
	}
	if len(closers) != 1 || closers[0] != gateway.Gateway(chatGateway) {
		t.Fatalf("the closers must hold the raw gateway, got %v", closers)
	}
}
