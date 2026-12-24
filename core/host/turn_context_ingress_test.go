package host

import (
	"context"
	"io"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestSubmitCarriesTheGatewayTurnContextToTheBridge(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 4)
		d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)
		_, stop := tapping(d)
		defer stop()

		turn := &contracts.TurnContext{Speaker: contracts.TurnSpeaker{Name: "jane", ID: "42"}}
		if err := d.submit(context.Background(), contracts.Inbound{
			Author:       "jane",
			Text:         "salut",
			Conversation: contracts.Conversation{Gateway: "gateway-a", ID: "c"},
			Context:      turn,
		}, exchange{}); err != nil {
			t.Fatal("submit reported a cancelled context")
		}
		select {
		case in := <-toBridge:
			if in.Turn == nil || in.Turn.Speaker.ID != "42" {
				t.Fatalf("input turn = %+v, want the gateway turn context", in.Turn)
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
		d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)
		_, stop := tapping(d)
		defer stop()

		if err := d.submit(context.Background(), contracts.Inbound{
			Author:       "jane",
			Text:         "salut",
			Conversation: contracts.Conversation{Gateway: "gateway-a", ID: "c"},
		}, exchange{}); err != nil {
			t.Fatal("submit reported a cancelled context")
		}
		select {
		case in := <-toBridge:
			if in.Turn != nil {
				t.Fatalf("input turn = %+v, want nil without a gateway context", in.Turn)
			}
		case <-time.After(time.Second):
			t.Fatal("driver did not pump the pushed input to the bridge")
		}
	})
}

func TestTurnContextNeverLeavesTheHostInBroadcasts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, make(chan contracts.Event, 4), make(chan contracts.Event, 4), io.Discard)
		seen, stop := tapping(d)
		defer stop()

		turn := &contracts.TurnContext{Speaker: contracts.TurnSpeaker{Name: "jane"}}
		d.fanOut(context.Background(), contracts.Event{T: eventwire.EventReply, Done: true, Text: "ok", Turn: turn})

		for _, event := range seen() {
			if event.Turn != nil {
				t.Fatalf("tap saw a turn context on %s: %+v", event.T, event.Turn)
			}
		}
		if len(seen()) == 0 {
			t.Fatal("the reply was not tapped at all")
		}
	})
}
