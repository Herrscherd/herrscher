package host

import (
	"context"
	"io"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestInputEventCarriesTheGatewayItCameFrom(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &fanRecorder{}
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 4)
		d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)
		_, stop := tapping(d)
		defer stop()

		if err := d.submit(context.Background(), contracts.Inbound{
			Author:       "you",
			Text:         "salut",
			Conversation: contracts.Conversation{Gateway: "gateway-a", ID: "c"},
		}, exchange{}); err != nil {
			t.Fatal("submit reported a cancelled context")
		}
		select {
		case in := <-toBridge:
			if in.Origin != "gateway-a" {
				t.Fatalf("input origin = %q, want the gateway the message came from, gateway-a", in.Origin)
			}
		case <-time.After(time.Second):
			t.Fatal("driver did not pump the pushed input to the bridge")
		}
	})
}
