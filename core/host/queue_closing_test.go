package host

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
	"github.com/Herrscherd/herrscher/core/localized"
)

func closingDriver(t *testing.T) (*sessionDriver, *socketTap) {
	t.Helper()
	tap := &socketTap{}
	driver := testDriver(driverNeeds{name: "api", link: bridgelink.New(make(chan contracts.Event, 1), make(chan contracts.Event, 1)), publish: tap.record})
	driver.queue = turnqueue.New[queued](1, time.Now, driver.announceQueue)
	return driver, tap
}

func assertClosedError(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, turnqueue.ErrClosed) {
		t.Fatalf("refusal = %v, want turnqueue.ErrClosed", err)
	}
	keyed, ok := errors.AsType[localized.SentinelError](err)
	if !ok || keyed.Key() != clitext.HostFaultQueueClosed {
		t.Fatalf("refusal %v carries no catalog key %q", err, clitext.HostFaultQueueClosed)
	}
}

func TestAMessageParkedAcrossTheClosingIsAbandonedWithATypedError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		driver, tap := closingDriver(t)
		if err := driver.enqueue(queued{ev: contracts.Event{T: eventwire.EventInput, Who: "leo", Text: "premier"}}); err != nil {
			t.Fatalf("first message refused: %v", err)
		}
		parked := make(chan error, 1)
		go func() {
			parked <- driver.enqueue(queued{ev: contracts.Event{T: eventwire.EventInput, Who: "leo", Text: "parké"}})
		}()
		synctest.Wait()
		if driver.queue.Blocked() != 1 {
			t.Fatal("the second message did not park on the full queue")
		}
		driver.abandonDrained(t.Context(), driver.queue.Close())
		assertClosedError(t, <-parked)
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
	})
}

func TestASessionSendAfterTheClosingIsRefusedWithTheClosingNotNotFound(t *testing.T) {
	driver, tap := closingDriver(t)
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	sessions.register("api", driver)
	driver.abandonDrained(t.Context(), driver.queue.Close())
	err := sessions.Submit(t.Context(), "api", contracts.Inbound{Author: "leo", Text: "passerelle"})
	assertClosedError(t, err)
	if _, missing := errors.AsType[*NotFoundError](err); missing {
		t.Fatal("a closing session was reported as not found")
	}
	if got := abandonedTexts(tap.snapshot()); len(got) != 1 || got[0] != "passerelle" {
		t.Fatalf("abandoned %q, want the refused gateway message", got)
	}
}
