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

func TestSubmitCarriesTheGatewayTurnContextToTheBridge(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 4)
		d, _, stop := startTapped(driverNeeds{name: "s1", following: followedBy(plugin.GatewaySet{Gateway: a, Reader: a}), link: bridgelink.New(toBridge, fromBridge)})
		defer stop()

		turn := &contracts.TurnContext{Speaker: contracts.TurnSpeaker{Name: "jane", ID: "42"}}
		if err := d.Engine.Submit(context.Background(), gateway.Inbound{
			Author:       "jane",
			Text:         "salut",
			Conversation: contracts.Conversation{Gateway: "gateway-a", ID: "c"},
			Context:      turn,
		}, exchange.Exchange{}, nil); err != nil {
			t.Fatal("submit reported a cancelled context")
		}
		select {
		case in := <-toBridge:
			if inputOf(in).Turn == nil || inputOf(in).Turn.Speaker.ID != "42" {
				t.Fatalf("input turn = %+v, want the gateway turn context", inputOf(in).Turn)
			}
		case <-time.After(time.Second):
			t.Fatal("driver did not pump the pushed input to the bridge")
		}
	})
}

func TestSubmitWithoutGatewayContextKeepsTurnNil(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 4)
		d, _, stop := startTapped(driverNeeds{name: "s1", following: followedBy(plugin.GatewaySet{Gateway: a, Reader: a}), link: bridgelink.New(toBridge, fromBridge)})
		defer stop()

		if err := d.Engine.Submit(context.Background(), gateway.Inbound{
			Author:       "jane",
			Text:         "salut",
			Conversation: contracts.Conversation{Gateway: "gateway-a", ID: "c"},
		}, exchange.Exchange{}, nil); err != nil {
			t.Fatal("submit reported a cancelled context")
		}
		select {
		case in := <-toBridge:
			if inputOf(in).Turn != nil {
				t.Fatalf("input turn = %+v, want nil without a gateway context", inputOf(in).Turn)
			}
		case <-time.After(time.Second):
			t.Fatal("driver did not pump the pushed input to the bridge")
		}
	})
}

func TestTurnContextNeverLeavesTheHostInBroadcasts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		d, seen, stop := startTapped(driverNeeds{
			name:      "s1",
			following: followedBy(plugin.GatewaySet{Gateway: a, Reader: a}),
			link:      bridgelink.New(make(chan contracts.Event, 4), make(chan contracts.Event, 4)),
		})
		defer stop()

		turn := &contracts.TurnContext{Speaker: contracts.TurnSpeaker{Name: "jane"}}
		d.Voice.Show(context.Background(), contracts.Event{Body: contracts.InputEvent{Text: "ok", Turn: turn}})

		for _, event := range seen() {
			if inputOf(event).Turn != nil {
				t.Fatalf("tap saw a turn context on %s: %+v", event.Body.Type(), inputOf(event).Turn)
			}
		}
		if len(seen()) == 0 {
			t.Fatal("the reply was not tapped at all")
		}
	})
}

func inputOf(event contracts.Event) contracts.InputEvent {
	input := eventview.BodyAs[contracts.InputEvent](event.Body)
	return input
}
