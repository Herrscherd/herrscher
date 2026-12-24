package host

import (
	"context"
	"io"
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func shutdownDriver(t *testing.T) (*sessionDriver, *socketTap) {
	t.Helper()
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "api", nil, make(chan contracts.Event, 1), make(chan contracts.Event, 1), io.Discard)
	tap := &socketTap{}
	driver.emitTap = tap.record
	driver.turn <- struct{}{}
	return driver, tap
}

func runPumpToEnd(ctx context.Context, driver *sessionDriver) {
	done := make(chan struct{})
	go func() {
		driver.pump(ctx)
		close(done)
	}()
	<-done
}

func abandonedTexts(events []contracts.Event) []string {
	var texts []string
	for idx := range events {
		if events[idx].T == eventwire.EventAbandoned {
			texts = append(texts, events[idx].Text)
		}
	}
	return texts
}

func TestPumpAbandonsEveryWaitingMessageWhenItStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		driver, tap := shutdownDriver(t)
		mustPush(t, driver.queue, inputFrame("un"))
		mustPush(t, driver.queue, inputFrame("deux"))
		waiting := driver.queue.snapshot()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		runPumpToEnd(ctx, driver)
		if got := abandonedTexts(tap.snapshot()); len(got) != 2 || got[0] != "un" || got[1] != "deux" {
			t.Fatalf("abandoned %q, want both waiting messages in order", got)
		}
		for _, message := range waiting {
			taken := countQueueOps(tap.snapshot(), message.id, contracts.QueueTaken)
			dropped := countQueueOps(tap.snapshot(), message.id, contracts.QueueDropped)
			if taken+dropped != 1 {
				t.Fatalf("message %s: %d taken and %d dropped events, want exactly one of them", message.id, taken, dropped)
			}
		}
		if n := driver.queue.pending(); n != 0 {
			t.Fatalf("the queue kept %d messages after the pump stopped", n)
		}
	})
}

func TestPumpAbandonsTheMessageItTookWhenItsTurnCannotStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		driver, tap := shutdownDriver(t)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan struct{})
		go func() {
			driver.pump(ctx)
			close(done)
		}()
		mustPush(t, driver.queue, inputFrame("pris"))
		synctest.Wait()
		if n := driver.queue.pending(); n != 0 {
			t.Fatalf("pending = %d, want the pump to have taken the message", n)
		}
		cancel()
		<-done
		if got := abandonedTexts(tap.snapshot()); len(got) != 1 || got[0] != "pris" {
			t.Fatalf("abandoned %q, want the message it took", got)
		}
	})
}

func countQueueOps(events []contracts.Event, messageID string, op contracts.QueueOp) int {
	count := 0
	for idx := range events {
		if events[idx].T == eventwire.EventQueue && events[idx].Value == messageID && events[idx].Queue != nil && events[idx].Queue.Op == op {
			count++
		}
	}
	return count
}
