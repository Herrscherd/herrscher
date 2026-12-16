package host

import (
	"context"
	"errors"
	"io"
	"strconv"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/historywire"
)

func mustStartDemux(ctx context.Context, t *testing.T, d *sessionDriver) {
	t.Helper()
	if err := d.startDemux(ctx); err != nil {
		t.Fatal(err)
	}
}

func awaitDemuxStopped(t *testing.T, d *sessionDriver) {
	t.Helper()
	d.demuxMu.Lock()
	done := d.demuxDone
	d.demuxMu.Unlock()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the bridge reader never stopped after its context ended")
	}
}

func TestTurnFrameSurvivesTheEndOfAProbeContext(t *testing.T) {
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	mustStartDemux(t.Context(), t, d)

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
	case frame := <-d.inbox:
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
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	mustStartDemux(t.Context(), t, d)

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
	case frame := <-d.inbox:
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

func TestDemuxStartsOnlyOnceForTheSession(t *testing.T) {
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 64)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	for range 5 {
		mustStartDemux(context.Background(), t, d)
	}

	const frames = 20
	for i := range frames {
		fromBridge <- contracts.Event{T: eventwire.EventReply, Text: strconv.Itoa(i)}
	}
	deadline := time.After(2 * time.Second)
	for want := range frames {
		select {
		case frame := <-d.inbox:
			if frame.Text != strconv.Itoa(want) {
				t.Fatalf("turn frame %d = %q, want %d: frames reordered", want, frame.Text, want)
			}
		case <-deadline:
			t.Fatalf("only %d of %d turn frames reached the inbox", want, frames)
		}
	}
}

func TestDemuxBacklogIsBoundedUntilTheTurnReadsIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 8)
		d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
		mustStartDemux(ctx, t, d)

		const total = turnFrameQueueLimit + 100
		var sent atomic.Int64
		finished := make(chan struct{})
		go func() {
			defer close(finished)
			for i := range total {
				fromBridge <- contracts.Event{T: eventwire.EventReply, Text: strconv.Itoa(i)}
				sent.Add(1)
			}
		}()

		synctest.Wait()
		select {
		case <-finished:
			t.Fatal("the sender passed the backlog limit with no turn reader: the demux buffers without bound")
		default:
		}
		if got, limit := sent.Load(), int64(turnFrameQueueLimit+cap(fromBridge)); got > limit {
			t.Fatalf("%d frames accepted with no turn reader, want at most %d", got, limit)
		}

		for want := range total {
			select {
			case frame := <-d.inbox:
				if frame.Text != strconv.Itoa(want) {
					t.Fatalf("turn frame %d = %q, want %d: frames reordered", want, frame.Text, want)
				}
			case <-time.After(2 * time.Second):
				t.Fatalf("only %d of %d turn frames reached the inbox", want, total)
			}
		}
		select {
		case <-finished:
		case <-time.After(2 * time.Second):
			t.Fatal("the sender stayed blocked after the turn reader drained the backlog")
		}
	})
}

func TestDemuxRefusesARestartOnceItsContextEnded(t *testing.T) {
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	first, cancelFirst := context.WithCancel(context.Background())
	mustStartDemux(first, t, d)
	cancelFirst()
	awaitDemuxStopped(t, d)

	if err := d.startDemux(t.Context()); !errors.Is(err, errDemuxStopped) {
		t.Fatalf("restart error = %v, want errDemuxStopped", err)
	}
}

func TestCompactionReturnsWhileTheTurnBacklogIsFull(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 1024)
		d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
		mustStartDemux(ctx, t, d)

		const backlog = turnFrameQueueLimit + 1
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

		for want := range backlog {
			select {
			case frame := <-d.inbox:
				if frame.Text != strconv.Itoa(want) {
					t.Fatalf("turn frame %d = %q, want %d: frames reordered", want, frame.Text, want)
				}
			case <-time.After(2 * time.Second):
				t.Fatalf("only %d of %d turn frames reached the inbox after the compaction", want, backlog)
			}
		}
	})
}

func TestHistoryReturnsWhileTheTurnBacklogIsFull(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		toBridge := make(chan contracts.Event, 4)
		fromBridge := make(chan contracts.Event, 1024)
		d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
		mustStartDemux(ctx, t, d)

		const backlog = turnFrameQueueLimit + 1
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

		for want := range backlog {
			select {
			case frame := <-d.inbox:
				if frame.Text != strconv.Itoa(want) {
					t.Fatalf("turn frame %d = %q, want %d: frames reordered", want, frame.Text, want)
				}
			case <-time.After(2 * time.Second):
				t.Fatalf("only %d of %d turn frames reached the inbox after the history call", want, backlog)
			}
		}
	})
}
