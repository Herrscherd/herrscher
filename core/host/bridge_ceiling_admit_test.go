package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestCompactionIsNotSentOnceTheCeilingIsReached(t *testing.T) {
	toBridge := make(chan contracts.Event, 64)
	fromBridge := make(chan contracts.Event, turnFrameHardLimit+16)
	d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	mustStartDemux(t.Context(), t, d)
	d.replies.open("holder")
	for i := range turnFrameHardLimit {
		fromBridge <- contracts.Event{T: eventwire.EventBackendNotice, Text: strconv.Itoa(i)}
	}
	waitForCeiling(t, d)

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	for range 20 {
		_, err := d.compactThroughBridge(ctx, contracts.CompactRequest{Trigger: contracts.TriggerManual}, func(contracts.BackendEvent) {})
		if !errors.Is(err, errTurnQueueFull) {
			t.Fatalf("compaction error = %v, want errTurnQueueFull", err)
		}
	}
	if got := len(toBridge); got != 0 {
		t.Fatalf("%d compaction requests reached the bridge at the ceiling, want none", got)
	}
}

func waitForCeiling(t *testing.T, d *sessionDriver) {
	t.Helper()
	if err := awaitCeiling(t, d, 2*time.Second); err != nil {
		t.Fatal(err)
	}
}

var errCeilingWaitTimedOut = errors.New("the demux did not declare the turn queue ceiling")

func awaitCeiling(t *testing.T, d *sessionDriver, timeout time.Duration) error {
	t.Helper()
	var failure error
	reached := holdsWithin(t, pollEvery(t, time.Millisecond), timeout, func() bool {
		err := d.replies.admit()
		switch {
		case errors.Is(err, errTurnQueueFull):
			return true
		case errors.Is(err, errDemuxStopped):
			failure = fmt.Errorf("the demux stopped before it declared the turn queue ceiling: %w", err)
			return true
		}
		return false
	})
	if !reached {
		return errCeilingWaitTimedOut
	}
	return failure
}

func TestAwaitCeilingReportsAStoppedDemux(t *testing.T) {
	d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", nil, make(chan contracts.Event), make(chan contracts.Event), io.Discard)
	d.replies.stop()
	err := awaitCeiling(t, d, 200*time.Millisecond)
	if !errors.Is(err, errDemuxStopped) {
		t.Fatalf("awaitCeiling after a stop = %v, want errDemuxStopped", err)
	}
}

func TestAwaitCeilingTimesOutWithoutACeiling(t *testing.T) {
	d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", nil, make(chan contracts.Event), make(chan contracts.Event), io.Discard)
	err := awaitCeiling(t, d, 20*time.Millisecond)
	if !errors.Is(err, errCeilingWaitTimedOut) {
		t.Fatalf("awaitCeiling without a ceiling = %v, want errCeilingWaitTimedOut", err)
	}
}
