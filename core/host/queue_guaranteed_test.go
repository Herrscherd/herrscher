package host

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/Herrscherd/herrscher/core/internal/session/live"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
)

func guaranteedDriver() *live.Session {
	return testDriver(driverNeeds{name: "api", link: bridgelink.New(make(chan contracts.Event, 1), make(chan contracts.Event, 1))})
}

func TestQueueRefusesToDropAHandoffSentWithSeedFrom(t *testing.T) {
	driver := guaranteedDriver()
	fx := newQueueFixtureFor(t, driver)
	if err := driver.Engine.Seed("tâche de spawn", backlog.Handoff{Delegated: true}); err != nil {
		t.Fatal("SeedFrom refused on an empty queue")
	}
	id := driver.Backlog.Waiting()[0].ID
	out, err := fx.run("queue", "drop", "--name", "api", "--id", id)
	if out != "" {
		t.Fatalf("a refused command answered %q", out)
	}
	if !errors.Is(err, turnqueue.ErrGuaranteed) {
		t.Fatalf("drop of a handoff = %v, want turnqueue.ErrGuaranteed", err)
	}
	if n := driver.Backlog.Len(); n != 1 {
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
			_, err := driver.Backlog.Ask(ctx, backlog.Seed{Task: "tâche attendue", TurnID: newTurnID()})
			done <- err
		}()
		synctest.Wait()
		if driver.Backlog.Len() != 1 {
			t.Fatal("the awaited seed never reached the queue")
		}
		id := driver.Backlog.Waiting()[0].ID
		out, err := fx.run("queue", "drop", "--name", "api", "--id", id)
		if out != "" {
			t.Fatalf("a refused command answered %q", out)
		}
		if !errors.Is(err, turnqueue.ErrGuaranteed) {
			t.Fatalf("drop of an awaited seed = %v, want turnqueue.ErrGuaranteed", err)
		}
		cancel()
		if err := <-done; !errors.Is(err, backlog.ErrTimeout) {
			t.Fatalf("awaited seed after cancel = %v, want backlog.ErrTimeout", err)
		}
	})
}
