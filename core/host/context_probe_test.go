package host

import (
	"context"
	"encoding/json"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/probewire"
)

func TestEncodeContextSizesIsTheJSONOfTheParts(t *testing.T) {
	parts := []contracts.InjectedPart{{Part: contracts.ContextMemory, Tokens: 1200, Items: new(2), Keys: []string{"m1", "m2"}}}
	raw, err := encodeContextSizes(parts)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	var back []contracts.InjectedPart
	if err := json.Unmarshal([]byte(raw), &back); err != nil || !sameJSON(t, back, parts) {
		t.Fatalf("encoded %q decodes to %+v (%v), want %+v", raw, back, err, parts)
	}
}

func TestProbeAnswerIsNotRelayedToGatewaysDuringATurn(t *testing.T) {
	var relayed []contracts.Event
	d := testDriver(driverNeeds{
		name:    "s1",
		link:    bridgelink.New(make(chan contracts.Event, 1), make(chan contracts.Event, 1)),
		publish: func(event contracts.Event) { relayed = append(relayed, event) },
	})
	answer := probewire.Answer(probewire.Probe("c3"), contracts.Event{T: probewire.EventSizes})
	if live := d.relayTurnEvent(context.Background(), &tokenGuard{}, answer, 5); live != 5 || len(relayed) != 0 {
		t.Fatalf("a probe answer during a turn was relayed %+v (live %d)", relayed, live)
	}
}
