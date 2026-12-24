package host

import (
	"context"
	"errors"
	"io"
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func guaranteedDriver() *sessionDriver {
	return newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "api", nil, make(chan contracts.Event, 1), make(chan contracts.Event, 1), io.Discard)
}

func TestQueueRefusesToDropAHandoffSentWithSeedFrom(t *testing.T) {
	driver := guaranteedDriver()
	fx := newQueueFixtureFor(t, driver)
	if !driver.SeedFrom("tâche de spawn", handoffSender{delegated: true}) {
		t.Fatal("SeedFrom refused on an empty queue")
	}
	id := driver.queue.snapshot()[0].id
	out, err := fx.run("queue", "drop", "--name", "api", "--id", id)
	if out != "" {
		t.Fatalf("a refused command answered %q", out)
	}
	if !errors.Is(err, errQueueGuaranteedDrop) {
		t.Fatalf("drop of a handoff = %v, want errQueueGuaranteedDrop", err)
	}
	if n := driver.queue.pending(); n != 1 {
		t.Fatalf("the refused handoff left the queue with %d entries, want 1", n)
	}
}

func TestQueueRefusesToDropAnAwaitedSeedSentWithSeedAndWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		driver := guaranteedDriver()
		fx := newQueueFixtureFor(t, driver)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() {
			_, err := driver.SeedAndWait(ctx, "tâche attendue")
			done <- err
		}()
		synctest.Wait()
		if driver.queue.pending() != 1 {
			t.Fatal("the awaited seed never reached the queue")
		}
		id := driver.queue.snapshot()[0].id
		out, err := fx.run("queue", "drop", "--name", "api", "--id", id)
		if out != "" {
			t.Fatalf("a refused command answered %q", out)
		}
		if !errors.Is(err, errQueueGuaranteedDrop) {
			t.Fatalf("drop of an awaited seed = %v, want errQueueGuaranteedDrop", err)
		}
		cancel()
		if err := <-done; !errors.Is(err, errSeedTimeout) {
			t.Fatalf("awaited seed after cancel = %v, want errSeedTimeout", err)
		}
	})
}
