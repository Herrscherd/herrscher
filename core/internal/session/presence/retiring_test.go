package presence

import (
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

const (
	lockWaitGrace = time.Second
	lockExitHold  = 150 * time.Millisecond
	fastBudget    = 25 * time.Millisecond
)

func TestRetiringWaitsForAnAcceptFailureStillRetiring(t *testing.T) {
	var warnings warntest.Buffer
	r := newRig(t, within(time.Minute), warningTo(&warnings))
	mustPut(r.records, "failed")
	r.records.furnish = func(string) *testRoom { return unreachableRoom(errUnreachable) }
	entered := make(chan struct{})
	release := make(chan struct{})
	releaseHalt := sync.OnceFunc(func() { close(release) })
	t.Cleanup(releaseHalt)
	halt := sync.OnceFunc(func() {
		close(entered)
		<-release
	})
	r.bridges.stop = func(string) error {
		halt()
		return nil
	}

	if err := r.openAlone(t.Context(), "failed"); err != nil {
		t.Fatal(err)
	}
	awaitDone(t, entered, "the failed session was never retired")
	retired := make(chan struct{})
	go func() {
		defer close(retired)
		r.retire("failed")
	}()
	select {
	case <-retired:
		t.Fatal("retiring returned while the accept failure of the session was still retiring")
	case <-time.After(100 * time.Millisecond):
	}

	releaseHalt()
	awaitDone(t, retired, "retiring did not return once the accept failure finished")
	if !strings.Contains(warnings.String(), errUnreachable.Error()) {
		t.Fatalf("retiring returned before the accept failure was reported: %q", warnings.String())
	}
}

func TestRetirementWaitingForTheLockKeepsItsGrace(t *testing.T) {
	t.Parallel()
	cases := map[string]func(t *testing.T, r *rig) (name string, operate func()){
		"retire":    retireLiveCase,
		"reconcile": reconcileArchivedCase,
		"opening":   refusedOpeningCase,
	}
	for title, setup := range cases {
		t.Run(title, func(t *testing.T) {
			t.Parallel()
			var warnings warntest.Buffer
			r := newRig(t, within(lockWaitGrace), warnedWithin(fastBudget), warningTo(&warnings))
			r.records.furnish = func(string) *testRoom { return lingeringRoom(lockExitHold) }
			name, operate := setup(t, r)

			r.lifecycle.Lock()
			finished := make(chan struct{})
			go func() {
				defer close(finished)
				operate()
			}()
			time.Sleep(lockWaitGrace + lockExitHold)
			r.lifecycle.Unlock()
			<-finished

			if warnings.String() != "" {
				t.Fatalf("a retirement that waited for the lock wrote warnings although its session stopped in time:\n%s", warnings.String())
			}
			if !isClosed(r.records.lastRoom(name).left) {
				t.Fatal("the session goroutine was still running when the operation returned: the retirement was not joined")
			}
		})
	}
}

func retireLiveCase(t *testing.T, r *rig) (string, func()) {
	t.Helper()
	mustPut(r.records, "dead")
	if err := r.openAlone(t.Context(), "dead"); err != nil {
		t.Fatal(err)
	}
	return "dead", func() { r.retire("dead") }
}

func reconcileArchivedCase(t *testing.T, r *rig) (string, func()) {
	t.Helper()
	mustPut(r.records, "archived")
	if err := r.openAlone(t.Context(), "archived"); err != nil {
		t.Fatal(err)
	}
	r.records.archive("archived")
	return "archived", func() { r.Reconcile(t.Context()) }
}

func refusedOpeningCase(t *testing.T, r *rig) (string, func()) {
	t.Helper()
	mustPut(r.records, "started")
	r.bridges.start = func(supervisor.Session, time.Duration) error { return errBridgeRefusedStart }
	return "started", func() {
		if err := r.openPersisting(t.Context(), "started", persisted); err == nil {
			t.Error("the opening returned no error, want the refused start")
		}
	}
}

func TestTeardownOverrunWarnsOnlyForTheSessionStillStopping(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var warnings warntest.Buffer
		r := newRig(t, warningTo(&warnings))
		stuck := make(chan struct{})
		defer close(stuck)
		r.bridges.stop = func(name string) error {
			if name == "blocked" {
				<-stuck
			}
			return nil
		}
		names := []string{"blocked", "healthy-a", "healthy-b"}
		mustPut(r.records, names...)
		for _, name := range names {
			if err := r.openAlone(t.Context(), name); err != nil {
				t.Fatal(err)
			}
		}

		window, cancel := r.newGrace()
		defer cancel()
		var retired []retirement
		r.lifecycle.Lock()
		for _, name := range names {
			retired = append(retired, r.retireAnywayLocked(name, window)...)
		}
		r.releaseLifecycle()
		r.awaitRetired(window, retired)
		awaitWarningsQuiet(t, r.Keeper)

		requireOverrunNamesOnly(t, warnings.String(), names[0], names[1:])
	})
}

func requireOverrunNamesOnly(t *testing.T, told, stuck string, healthy []string) {
	t.Helper()
	if named := strings.Count(told, strconv.Quote(stuck)); named != 1 {
		t.Fatalf("the blocked session was named %d times in the overrun warnings, want 1:\n%s", named, told)
	}
	for _, name := range healthy {
		if strings.Contains(told, strconv.Quote(name)) {
			t.Fatalf("session %s stopped in time but got an overrun warning:\n%s", name, told)
		}
	}
}

func TestRetiringSharesOneGraceBetweenHaltAndTeardown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		stuck := make(chan struct{})
		defer close(stuck)
		mustPut(r.records, "shared")
		r.records.furnish = func(string) *testRoom { return heldRoom(stuck) }
		r.bridges.stop = func(string) error {
			<-stuck
			return nil
		}
		if err := r.openAlone(t.Context(), "shared"); err != nil {
			t.Fatal(err)
		}

		start := time.Now()
		r.retire("shared")
		if elapsed := time.Since(start); elapsed > rigGrace {
			t.Fatalf("retiring took %v for one dead session, want at most one grace (%v)", elapsed, rigGrace)
		}
	})
}

func TestAStuckTeardownWarnsOnceForItsWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var warnings warntest.Buffer
		r := newRig(t, warningTo(&warnings))
		stuck := make(chan struct{})
		defer close(stuck)
		mustPut(r.records, "slow")
		r.records.furnish = func(string) *testRoom { return heldRoom(stuck) }
		r.bridges.stop = func(string) error {
			<-stuck
			return nil
		}
		if err := r.openAlone(t.Context(), "slow"); err != nil {
			t.Fatal(err)
		}

		r.retire("slow")
		awaitWarningsQuiet(t, r.Keeper)

		if got := strings.Count(warnings.String(), "\n"); got != 1 {
			t.Fatalf("a stuck teardown wrote %d overrun warnings, want 1:\n%s", got, warnings.String())
		}
	})
}

func TestRetireesGetAFreshWindowAfterTheInFlightWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var warnings warntest.Buffer
		r := newRig(t, warningTo(&warnings))
		batch := r.newBatch()

		time.Sleep(rigGrace)
		done := make(chan struct{})
		time.AfterFunc(exitHold, func() { close(done) })
		batch.retired = []retirement{{name: "retiree", live: liveSession{done: done}}}
		batch.await(r.Keeper)

		if warnings.String() != "" {
			t.Fatalf("a retiree that finished within its own grace was reported as overrun: %q", warnings.String())
		}
	})
}

func TestAcceptFailureAfterStopDoesNothing(t *testing.T) {
	var warnings warntest.Buffer
	r := newRig(t, warningTo(&warnings))
	mustPut(r.records, "late")
	if err := r.openAlone(t.Context(), "late"); err != nil {
		t.Fatal(err)
	}
	done := r.live["late"].done

	r.StopLive()
	r.acceptFailed("late", done, errUnreachable)

	if got := r.bridges.stopped.all(); len(got) != 0 {
		t.Fatalf("a bridge was halted by an accept failure after stop: %v", got)
	}
	if warnings.String() != "" {
		t.Fatalf("an accept failure after stop was warned: %q", warnings.String())
	}
}

func TestRetiringWaitsForTheRoomToStopAnswering(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		room := newRoom()
		room.answering = true
		r.records.furnish = func(string) *testRoom { return room }
		openAll(t, r, "rebound")

		returned := warntest.Background(func() { r.retire("rebound") })
		synctest.Wait()
		if !isClosed(room.left) || isClosed(returned) {
			t.Fatal("the retirement returned while the room still answered: a new opening would find it answering")
		}
		close(room.released)
		<-returned
		if r.isLive("rebound") {
			t.Fatal("the retired session stayed live")
		}
	})
}

func TestARoomIsClosedUnderTheLifecycle(t *testing.T) {
	r := newRig(t)
	room := newRoom()
	var closes, unlocked atomic.Int32
	room.onClose = func() {
		closes.Add(1)
		if r.lifecycle.TryLock() {
			r.lifecycle.Unlock()
			unlocked.Add(1)
		}
	}
	r.records.furnish = func(string) *testRoom { return room }
	openAll(t, r, "retired")

	r.retire("retired")

	if closes.Load() != 1 {
		t.Fatalf("the room was closed %d times, want 1", closes.Load())
	}
	if unlocked.Load() != 0 {
		t.Fatal("the room was closed without the lifecycle lock: a concurrent opening could still find it answering")
	}
}
