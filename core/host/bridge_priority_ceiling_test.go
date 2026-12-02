package host

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestClosedCeilingBeatsReadyBridge(t *testing.T) {
	toBridge := make(chan contracts.Event, 64)
	fromBridge := make(chan contracts.Event)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	d.compacting.Store(true)
	full := make(chan struct{})
	close(full)
	for range 200 {
		err := d.exchangeWithBridge(t.Context(), bridgeCall{
			request:   contracts.Event{T: "probe"},
			replies:   make(chan contracts.Event),
			full:      full,
			interrupt: true,
			overflow:  errTurnQueueFullAfterSend,
			ended:     func(context.Context) error { return context.Canceled },
			answer:    func(contracts.Event) (bool, error) { return false, nil },
		})
		if !errors.Is(err, errTurnQueueFull) {
			t.Fatalf("exchange error = %v, want errTurnQueueFull", err)
		}
	}
	if got := len(toBridge); got != 0 {
		t.Fatalf("%d requests reached the bridge past the ceiling, want none", got)
	}
	if got := d.interrupts.Load(); got != 0 {
		t.Fatalf("%d interrupts sent for a call refused at the ceiling, want none", got)
	}
}

func TestSentCallWithoutOverflowReportsAfterSend(t *testing.T) {
	toBridge := make(chan contracts.Event, 1)
	fromBridge := make(chan contracts.Event)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	full := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		result <- d.exchangeWithBridge(t.Context(), bridgeCall{
			request: contracts.Event{T: "probe"},
			replies: make(chan contracts.Event),
			full:    full,
			ended:   func(context.Context) error { return context.Canceled },
			answer:  func(contracts.Event) (bool, error) { return false, nil },
		})
	}()
	deadline := time.Now().Add(2 * time.Second)
	for len(toBridge) != 1 {
		if time.Now().After(deadline) {
			t.Fatal("the request was not handed to the bridge")
		}
		time.Sleep(time.Millisecond)
	}
	close(full)
	select {
	case err := <-result:
		if !errors.Is(err, errTurnQueueFullAfterSend) {
			t.Fatalf("exchange error = %v, want errTurnQueueFullAfterSend", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the exchange did not return once the turn queue filled up")
	}
}

func TestDemuxStoppedHasItsOwnCompactReason(t *testing.T) {
	reason, ok := knownCompactFailure(errDemuxStopped)
	if !ok || reason != eventwire.CompactReasonDemuxStopped {
		t.Fatalf("knownCompactFailure(errDemuxStopped) = %q, %v, want %q, true", reason, ok, eventwire.CompactReasonDemuxStopped)
	}
	key, ok := compactNoteKey("compaction.demux_stopped")
	if !ok || key != clitext.HealthNoteDemuxStopped {
		t.Fatalf("compactNoteKey(demux_stopped) = %q, %v, want %q, true", key, ok, clitext.HealthNoteDemuxStopped)
	}
}
