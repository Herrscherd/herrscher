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

func TestAdmittedCallAtCeilingEndsAtOnce(t *testing.T) {
	toBridge := make(chan contracts.Event)
	fromBridge := make(chan contracts.Event, turnFrameHardLimit+16)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	mustStartDemux(t.Context(), t, d)
	d.compactionWait = time.Minute

	done := make(chan error, 1)
	go func() {
		_, err := d.compactThroughBridge(t.Context(), contracts.CompactRequest{Trigger: contracts.TriggerManual}, func(contracts.BackendEvent) {})
		done <- err
	}()
	awaitCallOpened(t, d)
	time.Sleep(50 * time.Millisecond)

	for i := range turnFrameHardLimit {
		fromBridge <- contracts.Event{T: eventwire.EventBackendNotice, Text: strconv.Itoa(i)}
	}
	waitForCeiling(t, d)

	select {
	case err := <-done:
		if !errors.Is(err, errTurnQueueFull) {
			t.Fatalf("compaction error = %v, want errTurnQueueFull", err)
		}
	case <-time.After(time.Second):
		t.Fatal("the admitted compaction stayed blocked on its send at the ceiling until its deadline")
	}
	select {
	case <-toBridge:
		t.Fatal("the compaction request reached the bridge after the ceiling")
	default:
	}
}

func TestProbeAtCeilingAfterSendReportsNothingApplied(t *testing.T) {
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, turnFrameHardLimit+16)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	mustStartDemux(t.Context(), t, d)
	d.probeWait = time.Minute

	done := make(chan error, 1)
	go func() {
		_, err := d.sizeContext(t.Context())
		done <- err
	}()
	select {
	case <-toBridge:
	case <-time.After(2 * time.Second):
		t.Fatal("the probe never reached the bridge")
	}

	for i := range turnFrameHardLimit {
		fromBridge <- contracts.Event{T: eventwire.EventBackendNotice, Text: strconv.Itoa(i)}
	}
	select {
	case err := <-done:
		if !errors.Is(err, errTurnQueueFull) {
			t.Fatalf("probe error = %v, want errTurnQueueFull", err)
		}
		if errors.Is(err, errTurnQueueFullAfterSend) {
			t.Fatal("a read-only probe reported that the bridge may have applied it")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the probe stayed blocked at the turn queue ceiling until its deadline")
	}
}

func TestAdmitReportsDemuxStopBeforeCeiling(t *testing.T) {
	toBridge := make(chan contracts.Event, 64)
	fromBridge := make(chan contracts.Event, turnFrameHardLimit+16)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	ctx, stopDemux := context.WithCancel(t.Context())
	mustStartDemux(ctx, t, d)
	d.replies.open("holder")
	for i := range turnFrameHardLimit {
		fromBridge <- contracts.Event{T: eventwire.EventBackendNotice, Text: strconv.Itoa(i)}
	}
	waitForCeiling(t, d)

	stopDemux()
	awaitDemuxStopped(t, d)

	if err := d.replies.admit(); !errors.Is(err, errDemuxStopped) {
		t.Fatalf("admit after the demux stopped = %v, want errDemuxStopped", err)
	}
	_, err := d.compactThroughBridge(t.Context(), contracts.CompactRequest{Trigger: contracts.TriggerManual}, func(contracts.BackendEvent) {})
	if !errors.Is(err, errDemuxStopped) {
		t.Fatalf("compaction after the demux stopped = %v, want errDemuxStopped", err)
	}
}

func awaitCallOpened(t *testing.T, d *sessionDriver) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !d.replies.awaiting() {
		if time.Now().After(deadline) {
			t.Fatal("the call never registered its reply waiter")
		}
		time.Sleep(time.Millisecond)
	}
}
