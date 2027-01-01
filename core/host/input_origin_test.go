package host

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

func TestInputEventCarriesTheGatewayItCameFrom(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 4)
		d, _, stop := startTapped(driverNeeds{name: "s1", following: followedBy(plugin.GatewaySet{Gateway: a, Reader: a}), link: bridgelink.New(toBridge, fromBridge)})
		defer stop()

		if err := d.Engine.Submit(context.Background(), gateway.Inbound{
			Author:       "you",
			Text:         "salut",
			Conversation: contracts.Conversation{Gateway: "gateway-a", ID: "c"},
		}, exchange.Exchange{}, nil); err != nil {
			t.Fatal("submit reported a cancelled context")
		}
		select {
		case in := <-toBridge:
			if eventview.Of(in).Origin != "gateway-a" {
				t.Fatalf("input origin = %q, want the gateway the message came from, gateway-a", eventview.Of(in).Origin)
			}
		case <-time.After(time.Second):
			t.Fatal("driver did not pump the pushed input to the bridge")
		}
	})
}
