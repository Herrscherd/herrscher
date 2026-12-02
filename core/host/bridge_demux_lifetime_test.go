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

func TestTurnFrameSurvivesTheEndOfAProbeContext(t *testing.T) {
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	d.startDemux(t.Context())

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
	d.startDemux(t.Context())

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
	lifetime, stopLifetime := context.WithCancel(context.Background())
	defer stopLifetime()
	d.startDemux(lifetime)

	readerCtx, cancelReader := context.WithCancel(context.Background())
	cancelReader()
	d.startDemux(readerCtx)

	const frames = 20
	for i := range frames {
		fromBridge <- contracts.Event{T: eventwire.EventReply, Text: strconv.Itoa(i)}
	}
	for want := range frames {
		select {
		case frame := <-d.inbox:
			if frame.Text != strconv.Itoa(want) {
				t.Fatalf("turn frame %d = %q, want %d: frames reordered", want, frame.Text, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("only %d of %d turn frames reached the inbox", want, frames)
		}
	}
}
