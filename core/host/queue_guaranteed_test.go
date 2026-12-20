package host

import (
	"context"
	"errors"
	"io"
	"runtime"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func guaranteedDriver() *sessionDriver {
	return newSessionDriver(newHostMessages(), clitext.NewMessages(), "api", nil, make(chan contracts.Event, 1), make(chan contracts.Event, 1), io.Discard)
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
	driver := guaranteedDriver()
	fx := newQueueFixtureFor(t, driver)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() {
		driver.SeedAndWait(ctx, "tâche attendue")
		close(done)
	}()
	deadline := time.Now().Add(10 * time.Second)
	for driver.queue.pending() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the awaited seed never reached the queue")
		}
		runtime.Gosched()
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
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("SeedAndWait did not return after its context ended")
	}
}
