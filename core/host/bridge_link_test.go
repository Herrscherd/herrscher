package host

import (
	"context"
	"errors"
	"io"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

func mustStartLink(ctx context.Context, t *testing.T, d *sessionDriver) {
	t.Helper()
	if err := d.link.Start(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestTurnFrameSurvivesTheEndOfAProbeContext(t *testing.T) {
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	d := newSessionDriver(clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	mustStartLink(t.Context(), t, d)

	probeCtx, cancelProbe := context.WithCancel(context.Background())
	probed := make(chan error, 1)
	go func() {
		_, err := d.sizeContext(probeCtx)
		probed <- err
	}()
	<-toBridge
	cancelProbe()
	if err := <-probed; !errors.Is(err, context.Canceled) {
		t.Fatalf("probe error = %v, want context.Canceled", err)
	}

	fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "fin", Done: true}
	select {
	case frame := <-d.link.Frames():
		if frame.Text != "fin" || !frame.Done {
			t.Fatalf("the turn reader got %+v, want the reply of the turn", frame)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the turn reply never reached the turn reader after the probe context ended")
	}
}

func TestHistoryCallKeepsTurnFramesForTheTurnReader(t *testing.T) {
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	d := newSessionDriver(clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	mustStartLink(t.Context(), t, d)

	historyCtx, cancelHistory := context.WithCancel(context.Background())
	defer cancelHistory()
	request := contracts.Event{T: "history_request", Who: "h1"}
	historyDone := make(chan error, 1)
	go func() {
		historyDone <- d.historyThroughBridge(historyCtx, request, func(contracts.Event) (bool, error) { return false, nil })
	}()
	<-toBridge
	fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "fin", Done: true}

	select {
	case frame := <-d.link.Frames():
		if frame.Text != "fin" {
			t.Fatalf("the turn reader got %+v, want the reply of the turn", frame)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the turn reply was consumed by the history call and never reached the turn reader")
	}
	cancelHistory()
	if err := <-historyDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("history error = %v, want context.Canceled", err)
	}
}

func TestCompactionReturnsWhileTheTurnBacklogIsFull(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 1024)
		d := newSessionDriver(clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
		mustStartLink(ctx, t, d)

		const backlog = bridgelink.Backlog + 1
		for i := range backlog {
			fromBridge <- contracts.Event{T: eventwire.EventBackendNotice, Text: strconv.Itoa(i)}
		}
		synctest.Wait()

		compacted := make(chan error, 1)
		go func() {
			_, err := d.compactThroughBridge(ctx, contracts.CompactRequest{Trigger: contracts.TriggerManual}, func(contracts.BackendEvent) {})
			compacted <- err
		}()
		var request contracts.Event
		select {
		case request = <-toBridge:
		case <-time.After(2 * time.Second):
			t.Fatal("the compaction request never reached the bridge")
		}
		fromBridge <- compactwire.Answer(request, contracts.Event{T: compactwire.EventResult, Text: "ok", Done: true})
		select {
		case err := <-compacted:
			if err != nil {
				t.Fatalf("compaction error = %v, want its result", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("the compaction result stayed behind the full turn backlog")
		}

		awaitTurnFrames(t, d, backlog, " after the compaction")
	})
}

func TestHistoryReturnsWhileTheTurnBacklogIsFull(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 1024)
		d := newSessionDriver(clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
		mustStartLink(ctx, t, d)

		const backlog = bridgelink.Backlog + 1
		for i := range backlog {
			fromBridge <- contracts.Event{T: eventwire.EventBackendNotice, Text: strconv.Itoa(i)}
		}
		synctest.Wait()

		request := contracts.Event{T: historywire.EventRead, Who: "h1"}
		historied := make(chan error, 1)
		go func() {
			historied <- d.historyThroughBridge(ctx, request, func(contracts.Event) (bool, error) { return true, nil })
		}()
		select {
		case <-toBridge:
		case <-time.After(2 * time.Second):
			t.Fatal("the history request never reached the bridge")
		}
		fromBridge <- contracts.Event{T: historywire.EventHistory, Who: "h1", Done: true}
		select {
		case err := <-historied:
			if err != nil {
				t.Fatalf("history error = %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("the history answer stayed behind the full turn backlog")
		}

		awaitTurnFrames(t, d, backlog, " after the history call")
	})
}

func awaitTurnFrames(t *testing.T, d *sessionDriver, count int, suffix string) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for want := range count {
		select {
		case frame := <-d.link.Frames():
			if frame.Text != strconv.Itoa(want) {
				t.Fatalf("turn frame %d = %q, want %d: frames reordered", want, frame.Text, want)
			}
		case <-deadline:
			t.Fatalf("only %d of %d turn frames reached the inbox%s", want, count, suffix)
		}
	}
}
