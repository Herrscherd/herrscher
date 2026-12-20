package host

import (
	"errors"
	"io"
	"runtime"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/localized"
)

func closingDriver(t *testing.T) (*sessionDriver, *socketTap) {
	t.Helper()
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "api", nil, make(chan contracts.Event, 1), make(chan contracts.Event, 1), io.Discard)
	tap := &socketTap{}
	driver.emitTap = tap.record
	driver.queue = newInputQueue(1)
	driver.queue.changed = driver.announceQueue
	return driver, tap
}

func assertClosedError(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, errQueueClosed) {
		t.Fatalf("refusal = %v, want errQueueClosed", err)
	}
	keyed, ok := errors.AsType[localized.SentinelError](err)
	if !ok || keyed.Key() != clitext.HostFaultQueueClosed {
		t.Fatalf("refusal %v carries no catalog key %q", err, clitext.HostFaultQueueClosed)
	}
}

func TestAMessageParkedAcrossTheClosingIsAbandonedWithATypedError(t *testing.T) {
	driver, tap := closingDriver(t)
	if err := driver.enqueue(queued{ev: contracts.Event{T: eventwire.EventInput, Who: "leo", Text: "premier"}}); err != nil {
		t.Fatalf("first message refused: %v", err)
	}
	parked := make(chan error, 1)
	go func() {
		parked <- driver.enqueue(queued{ev: contracts.Event{T: eventwire.EventInput, Who: "leo", Text: "parké"}})
	}()
	deadline := time.Now().Add(10 * time.Second)
	for driver.queue.parkedPushers() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the second message never parked on the full queue")
		}
		runtime.Gosched()
	}
	driver.abandonDrained(t.Context(), driver.queue.drain())
	select {
	case err := <-parked:
		assertClosedError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("the parked message never returned after the queue closed")
	}
	if err := driver.enqueue(queued{ev: contracts.Event{T: eventwire.EventInput, Who: "leo", Text: "après"}}); err != nil {
		assertClosedError(t, err)
	} else {
		t.Fatal("a message sent after the closing was accepted")
	}
	got := abandonedTexts(tap.snapshot())
	want := map[string]int{"premier": 1, "parké": 1, "après": 1}
	counts := make(map[string]int)
	for _, text := range got {
		counts[text]++
	}
	for text, n := range want {
		if counts[text] != n {
			t.Fatalf("abandoned %q %d times, want %d: all abandoned %q", text, counts[text], n, got)
		}
	}
}

func TestASessionSendAfterTheClosingIsRefusedWithTheClosingNotNotFound(t *testing.T) {
	driver, tap := closingDriver(t)
	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	sessions.register("api", driver)
	driver.abandonDrained(t.Context(), driver.queue.drain())
	err := sessions.Submit(t.Context(), "api", contracts.Inbound{Author: "leo", Text: "passerelle"})
	assertClosedError(t, err)
	if _, missing := errors.AsType[*NotFoundError](err); missing {
		t.Fatal("a closing session was reported as not found")
	}
	if got := abandonedTexts(tap.snapshot()); len(got) != 1 || got[0] != "passerelle" {
		t.Fatalf("abandoned %q, want the refused gateway message", got)
	}
}
