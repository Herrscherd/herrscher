package host

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

func fullQueueDriver(t *testing.T, enqueueTimeout time.Duration) (*live.Session, *socketTap) {
	t.Helper()
	tap := &socketTap{}
	driver := testDriver(driverNeeds{name: "api", link: bridgelink.New(make(chan contracts.Event, 1), make(chan contracts.Event, 1)), publish: tap.record, queueCapacity: 1, enqueueTimeout: enqueueTimeout})
	mustPush(t, driver.Backlog, inputFrame("occupe"))
	return driver, tap
}

func TestAFullQueueRefusingASeedFromAnnouncesItOnceWithItsTask(t *testing.T) {
	driver, tap := fullQueueDriver(t, 10*time.Millisecond)
	if driver.Engine.Seed("tâche refusée", backlog.Handoff{}) == nil {
		t.Fatal("SeedFrom on a full queue reported a delivery")
	}
	if got := abandonedTexts(tap.snapshot()); len(got) != 1 || got[0] != "tâche refusée" {
		t.Fatalf("abandoned %q, want exactly the refused task once", got)
	}
}

func TestAFullQueueRefusingASubmitAnnouncesItOnceWhenItsSendIsCancelled(t *testing.T) {
	driver, tap := fullQueueDriver(t, time.Minute)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := driver.Engine.Submit(ctx, contracts.Inbound{Author: "leo", Text: "passerelle"}, exchange.Exchange{}, nil); !errors.Is(err, turnqueue.ErrCanceled) {
		t.Fatalf("submit on a full queue with a cancelled context = %v, want turnqueue.ErrCanceled", err)
	}
	if got := abandonedTexts(tap.snapshot()); len(got) != 1 || got[0] != "passerelle" {
		t.Fatalf("abandoned %q, want exactly the gateway message once", got)
	}
}

func TestAFullQueueRefusingASeedAndWaitAnnouncesItOnceWhenItsSendIsCancelled(t *testing.T) {
	driver, tap := fullQueueDriver(t, time.Minute)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := driver.Backlog.Ask(ctx, backlog.Seed{Task: "attendue", TurnID: newTurnID()}); err == nil {
		t.Fatal("SeedAndWait on a full queue with a cancelled context reported an answer")
	}
	if got := abandonedTexts(tap.snapshot()); len(got) != 1 || got[0] != "attendue" {
		t.Fatalf("abandoned %q, want exactly the awaited seed once", got)
	}
}

func reportingTo(sessions *sessionTable) *coordination.Coordinator {
	world := newCoordinationWorld(&fakeLifecycle{}, state.Session{Name: "api", Worktree: "/wt/api"}, state.Session{Name: "worker", Worktree: "/wt/worker", Parent: "api"})
	world.inbox = sessions
	return world.coordinator()
}

func TestASeedRetriedAgainstAFullQueueIsAnnouncedOnceWhenItIsGivenUp(t *testing.T) {
	driver, tap := fullQueueDriver(t, 10*time.Millisecond)
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	sessions.register(driver)
	c := reportingTo(sessions)
	ctx, cancel := context.WithTimeout(t.Context(), 400*time.Millisecond)
	defer cancel()
	if _, err := c.Report(ctx, contracts.ReportRequest{FromSession: "worker", Summary: "tâche relancée"}); err == nil {
		t.Fatal("the report was delivered into a full queue")
	}
	if got := abandonedTexts(tap.snapshot()); len(got) != 1 || !strings.Contains(got[0], "tâche relancée") {
		t.Fatalf("abandoned %q after the retries, want the task announced once and not per attempt", got)
	}
}

func TestASeedGateRunsADeliveryOutsideItsLock(t *testing.T) {
	gate := newSeedGate(clitext.NewMessages(), "api", io.Discard, fixedLanguage(i18n.English))
	outsideLock := false
	gate.admit(clitext.SeedLateEvent, func() {
		outsideLock = gate.mu.TryLock()
		if outsideLock {
			gate.mu.Unlock()
		}
	})
	if !outsideLock {
		t.Fatal("the delivery ran while the gate lock was held: its writes would block every other admit")
	}
}

func TestASeedRetriedUntilItsAttemptsRunOutIsAnnouncedOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		driver, tap := fullQueueDriver(t, 10*time.Millisecond)
		sessions := newSessionTable(clitext.NewMessages(), nil, nil)
		sessions.register(driver)
		c := reportingTo(sessions)
		if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "worker", Summary: "tâche épuisée"}); err == nil {
			t.Fatal("the report was delivered into a full queue")
		}
		if got := abandonedTexts(tap.snapshot()); len(got) != 1 || !strings.Contains(got[0], "tâche épuisée") {
			t.Fatalf("abandoned %q after the attempts ran out, want the task announced exactly once", got)
		}
	})
}

func TestAQueueEventIsPublishedWhileAOneShotSeedWritesItsTranscript(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		published := make(chan contracts.Event, 1)
		runtime := oneShotSeedRuntime{
			asked:       seedDesk(t),
			persists:    newPersistWrites(),
			messages:    clitext.NewMessages(),
			publish:     func(_ string, event contracts.Event) { published <- event },
			record:      func(string, transcripts.Entry) error { return nil },
			recordUsage: func(context.Context, state.Session, []usage.Record) {},
		}
		driver, gate := seedDriver(state.Session{Person: authz.LocalPersonID, Name: "seed-q"}, runtime)
		gate.deliverMu.Lock()
		defer gate.deliverMu.Unlock()
		done := make(chan struct{})
		go func() {
			driver.Publish(contracts.Event{T: eventwire.EventQueue, Value: "q1", Queue: &contracts.QueueChange{Op: contracts.QueueAdded}})
			close(done)
		}()
		<-done
		if got := <-published; got.T != eventwire.EventQueue {
			t.Fatalf("published %+v, want the queue event", got)
		}
	})
}

func TestASeedGateSerializesItsDeliveries(t *testing.T) {
	gate := newSeedGate(clitext.NewMessages(), "api", io.Discard, fixedLanguage(i18n.English))
	overlapped := false
	gate.admit(clitext.SeedLateEvent, func() {
		if gate.deliverMu.TryLock() {
			gate.deliverMu.Unlock()
			overlapped = true
		}
	})
	if overlapped {
		t.Fatal("a delivery ran without holding the delivery lock: two late deliveries could overlap")
	}
}
