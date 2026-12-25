package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/metrics"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

func TestTurnMetricsCountStartCompleteAbandon(t *testing.T) {
	a := &fanRecorder{}
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	m := metrics.NewRegistry()
	d := testDriver(driverNeeds{
		name:      "s1",
		following: followedBy(contracts.GatewaySet{Gateway: a, Reader: a}),
		link:      bridgelink.New(toBridge, fromBridge),
		metrics:   m,
	})
	mustStartLink(t.Context(), t, d)

	fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "ok", Done: true}
	d.awaitTurn(context.Background(), tokenGuard{})

	d.link.HangUp()
	d.awaitTurn(context.Background(), tokenGuard{})

	s := m.Snapshot()
	if s.TurnsStarted != 2 {
		t.Fatalf("turns started = %d, want 2", s.TurnsStarted)
	}
	if s.TurnsCompleted != 1 {
		t.Fatalf("turns completed = %d, want 1", s.TurnsCompleted)
	}
	if s.TurnsAbandoned != 1 {
		t.Fatalf("turns abandoned = %d, want 1", s.TurnsAbandoned)
	}
}
