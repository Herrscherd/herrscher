package host

import (
	"context"
	"errors"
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
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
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
	deadline := time.Now().Add(2 * time.Second)
	for {
		err := d.replies.admit()
		if errors.Is(err, errTurnQueueFull) {
			return
		}
		if errors.Is(err, errDemuxStopped) {
			t.Fatal("the demux stopped before it declared the turn queue ceiling")
		}
		if time.Now().After(deadline) {
			t.Fatal("the demux did not declare the turn queue ceiling")
		}
		time.Sleep(time.Millisecond)
	}
}
