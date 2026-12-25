package host

import (
	"context"
	"errors"
	"io"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

func TestCompactionExchangeStopsReadingAtTheCeiling(t *testing.T) {
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 8)
	d := newSessionDriver(clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	demuxCtx, stopDemux := context.WithCancel(context.Background())
	defer stopDemux()
	mustStartLink(demuxCtx, t, d)

	compactCtx, cancelCompact := context.WithCancel(context.Background())
	defer cancelCompact()
	compactErr := make(chan error, 1)
	go func() {
		_, err := d.compactThroughBridge(compactCtx, contracts.CompactRequest{Trigger: contracts.TriggerManual}, func(contracts.BackendEvent) {})
		compactErr <- err
	}()
	select {
	case <-toBridge:
	case <-time.After(2 * time.Second):
		t.Fatal("the compaction request never reached the bridge")
	}

	const sent = bridgelink.Ceiling + 500
	var accepted atomic.Int64
	taken := make(chan struct{}, sent)
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for i := range sent {
			select {
			case fromBridge <- contracts.Event{T: eventwire.EventBackendNotice, Text: strconv.Itoa(i)}:
				accepted.Add(1)
				taken <- struct{}{}
			case <-stop:
				return
			}
		}
	}()
	awaitSignal(t, taken, "the reader took the frames up to the ceiling", func() bool {
		return accepted.Load() >= int64(bridgelink.Ceiling)
	})
	select {
	case err := <-compactErr:
		if !errors.Is(err, bridgelink.ErrFullAfterSend) {
			t.Fatalf("compaction error = %v, want bridgelink.ErrFullAfterSend", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the compaction stayed blocked at the turn queue ceiling")
	}
	awaitSignal(t, taken, "the reader stopped on the full channel", func() bool {
		return len(fromBridge) == cap(fromBridge)
	})
	if got := accepted.Load(); got > int64(bridgelink.Ceiling+cap(fromBridge)) {
		t.Fatalf("%d frames accepted during an unanswered compaction, want at most %d: the backlog has no ceiling", got, bridgelink.Ceiling+cap(fromBridge))
	}
}

func TestCompactionWithoutAnswerReturnsItsDeadline(t *testing.T) {
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	d := newSessionDriver(clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	mustStartLink(t.Context(), t, d)
	d.compactionWait = 50 * time.Millisecond

	done := make(chan error, 1)
	go func() {
		_, err := d.compactThroughBridge(t.Context(), contracts.CompactRequest{Trigger: contracts.TriggerManual}, func(contracts.BackendEvent) {})
		done <- err
	}()
	select {
	case <-toBridge:
	case <-time.After(2 * time.Second):
		t.Fatal("the compaction request never reached the bridge")
	}

	select {
	case err := <-done:
		if !errors.Is(err, errCompactionTimeout) {
			t.Fatalf("compaction error = %v, want errCompactionTimeout", err)
		}
		if reason, ok := knownCompactFailure(err); !ok || reason != eventwire.CompactReasonCompactionTimeout {
			t.Fatalf("failure reason = %q, %v, want %q", reason, ok, eventwire.CompactReasonCompactionTimeout)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the compaction never returned after its deadline")
	}
}
