package presence

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

const exitHold = 50 * time.Millisecond

var (
	errBridgeRefusedStart = errors.New("the bridge refused the start")
	errUnreachable        = errors.New("the session can no longer be reached")
)

func TestSessionArchivedWhileItsBridgeStartsIsNotLeftLive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		mustPut(r.records, "archived")
		r.records.furnish = func(string) *testRoom { return lingeringRoom(exitHold) }
		r.bridges.start = func(supervisor.Session, time.Duration) error {
			r.records.archive("archived")
			return nil
		}

		if err := r.openBridgedAndAwait(t.Context(), "archived"); err != nil {
			t.Fatalf("opening = %v", err)
		}
		if r.isLive("archived") {
			t.Fatal("a session archived while its bridge started stayed live")
		}
		if got := r.bridges.stopped.all(); len(got) != 1 {
			t.Fatalf("the bridge of the archived session was halted %d times, want 1", len(got))
		}
		room := r.records.lastRoom("archived")
		if !isClosed(room.left) {
			t.Fatal("the session goroutine of an archived session was still running when the opening returned")
		}
		if !isClosed(room.closed) {
			t.Fatal("an archived session still takes calls once the opening has returned")
		}
	})
}

func TestRefusedBridgeLeavesAnAlreadyLiveSessionListening(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "live")
	if err := r.openAlone(t.Context(), "live"); err != nil {
		t.Fatal(err)
	}
	r.bridges.start = func(supervisor.Session, time.Duration) error { return supervisor.ErrStillStopping }

	if err := r.openPersisting(t.Context(), "live", persisted); !errors.Is(err, supervisor.ErrStillStopping) {
		t.Fatalf("opening = %v, want ErrStillStopping", err)
	}
	if !r.isLive("live") {
		t.Fatal("a refused bridge dropped a session that was already live")
	}
	if isClosed(r.records.lastRoom("live").closed) {
		t.Fatal("the live session was closed by a refused bridge")
	}
}

func TestFailedPersistOfALiveSessionJoinsItsGoroutine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		mustPut(r.records, "unsaved")
		r.records.furnish = func(string) *testRoom { return lingeringRoom(exitHold) }
		errPersist := errors.New("persist failed")

		err := r.openPersisting(t.Context(), "unsaved", func() error { return errPersist })
		if !errors.Is(err, errPersist) {
			t.Fatalf("opening = %v, want %v", err, errPersist)
		}
		room := r.records.lastRoom("unsaved")
		if !isClosed(room.left) {
			t.Fatal("the session goroutine of a session whose persist failed was still running when the opening returned")
		}
		if r.isLive("unsaved") {
			t.Fatal("a session whose persist failed stayed live")
		}
		if !isClosed(room.closed) {
			t.Fatal("a session whose persist failed still takes calls once the opening has returned")
		}
		if got := r.bridges.started.all(); len(got) != 0 {
			t.Fatalf("a bridge was launched for a session whose persist failed: %v", got)
		}
		if got := r.bridges.stopped.all(); len(got) != 1 || got[0] != "unsaved" {
			t.Fatalf("halted bridges = %v, want the one of the failed persist", got)
		}
	})
}

func TestRefusedStartJoinsTheSessionGoroutine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		mustPut(r.records, "refused")
		r.records.furnish = func(string) *testRoom { return lingeringRoom(exitHold) }
		r.bridges.start = func(supervisor.Session, time.Duration) error { return errBridgeRefusedStart }

		if err := r.openBridgedAndAwait(t.Context(), "refused"); !errors.Is(err, errBridgeRefusedStart) {
			t.Fatalf("opening = %v, want %v", err, errBridgeRefusedStart)
		}
		if !isClosed(r.records.lastRoom("refused").left) {
			t.Fatal("the session goroutine of a refused start was still running when the opening returned")
		}
		if r.isLive("refused") {
			t.Fatal("a session whose start was refused stayed live")
		}
	})
}

func TestARoomThatDoesNotOpenStartsNoBridge(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "shut")
	r.records.refuse = func(string) error { return errUnreachable }

	if err := r.openPersisting(t.Context(), "shut", persisted); !errors.Is(err, errUnreachable) {
		t.Fatalf("opening = %v, want %v", err, errUnreachable)
	}
	if r.isLive("shut") {
		t.Fatal("a session that could not be opened was marked live")
	}
	if got := r.bridges.started.all(); len(got) != 0 {
		t.Fatalf("a bridge was launched for a session nobody can reach: %v", got)
	}
}

func TestSettledStopStartsEachStuckSessionOnce(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "stuck")
	settled := make(chan struct{})
	var stillStopping atomic.Bool
	stillStopping.Store(true)
	r.bridges.stopping = func(string) <-chan struct{} {
		if stillStopping.Load() {
			return settled
		}
		return nil
	}

	for range 2 {
		if err := r.openBridgedAndAwait(t.Context(), "stuck"); !errors.Is(err, supervisor.ErrStillStopping) {
			t.Fatalf("start beside a stopping bridge = %v, want ErrStillStopping", err)
		}
	}
	stillStopping.Store(false)
	close(settled)
	<-r.relaunches.Settled()
	if got := r.bridges.started.all(); len(got) != 1 {
		t.Fatalf("the bridge was started %d times after its stop settled, want 1", len(got))
	}
}

func TestRetryKeepsTheRetirementOfItsFirstAttempt(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "retried")
	r.bridges.start = func(supervisor.Session, time.Duration) error {
		if len(r.bridges.started.all()) == 1 {
			return supervisor.ErrStillStopping
		}
		return errBridgeRefusedStart
	}

	batch, err := r.openBridged(t.Context(), "retried")
	defer batch.cancel()
	if got := r.bridges.started.all(); len(got) != 2 {
		t.Fatalf("the bridge was started %d times, want 2: the retry after a settled stop did not happen", len(got))
	}
	if !errors.Is(err, errBridgeRefusedStart) {
		t.Fatalf("opening = %v, want the retry's error %v", err, errBridgeRefusedStart)
	}
	if len(batch.retired) != 2 {
		t.Fatalf("got %d retirements, want 2: the retry overwrote the retirement of the first attempt", len(batch.retired))
	}
	for _, retiree := range batch.retired {
		if retiree.name != "retried" {
			t.Fatalf("retirement names %q, want %q", retiree.name, "retried")
		}
	}
	r.awaitRetired(batch.window, batch.retired)
	for idx, retiree := range batch.retired {
		if !isClosed(retiree.live.done) {
			t.Fatalf("retirement %d was not joined: its session goroutine is still running", idx)
		}
	}
}

func TestSlowStartCannotResurrectAStoppedSession(t *testing.T) {
	r := newRig(t, within(20*time.Millisecond))
	mustPut(r.records, "slow")
	var running atomic.Bool
	entered := make(chan struct{})
	release := make(chan struct{})
	releaseStart := sync.OnceFunc(func() { close(release) })
	t.Cleanup(releaseStart)
	r.bridges.start = func(supervisor.Session, time.Duration) error {
		close(entered)
		<-release
		running.Store(true)
		return nil
	}
	r.bridges.stop = func(string) error {
		running.Store(false)
		return nil
	}

	opened := make(chan error, 1)
	go func() { opened <- r.openPersisting(t.Context(), "slow", persisted) }()
	awaitDone(t, entered, "the bridge start was never reached")
	retired := make(chan struct{})
	go func() {
		defer close(retired)
		r.retire("slow")
	}()
	time.Sleep(100 * time.Millisecond)
	releaseStart()

	if err := <-opened; err != nil {
		t.Fatal(err)
	}
	awaitDone(t, retired, "the retirement never returned")
	if running.Load() {
		t.Fatal("a bridge start that outlived the grace resurrected a session that had been retired")
	}
}

func TestStillStoppingStartLeavesTheSessionDownAndTheLifecycleFree(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "stopping")
	r.bridges.start = func(supervisor.Session, time.Duration) error { return supervisor.ErrStillStopping }

	if err := r.openPersisting(t.Context(), "stopping", persisted); !errors.Is(err, supervisor.ErrStillStopping) {
		t.Fatalf("opening = %v, want ErrStillStopping", err)
	}
	if r.isLive("stopping") {
		t.Fatal("a session whose bridge did not start was marked live")
	}
	if !r.lifecycle.TryLock() {
		t.Fatal("the lifecycle stayed held after a refused start")
	}
	r.lifecycle.Unlock()
}

func TestRefusalSettledBeforeItsRetryStartsTheBridgeAtOnce(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "settled")
	settled := make(chan struct{})
	defer close(settled)
	var checks atomic.Int32
	r.bridges.stopping = func(string) <-chan struct{} {
		if checks.Add(1) == 1 {
			return settled
		}
		return nil
	}

	if err := r.openBridgedAndAwait(t.Context(), "settled"); err != nil {
		t.Fatalf("a start refused by a stop that settled meanwhile = %v, want it to start at once", err)
	}
	if got := r.bridges.started.all(); len(got) != 1 {
		t.Fatalf("the bridge was started %d times after its stop settled, want 1", len(got))
	}
	if !r.isLive("settled") {
		t.Fatal("the session whose stop settled was not live after its retry")
	}
}

func TestRefusalWithNoStopInProgressIsNotRetriedInALoop(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "refused")
	r.bridges.start = func(supervisor.Session, time.Duration) error { return supervisor.ErrStillStopping }

	if err := r.openBridgedAndAwait(t.Context(), "refused"); !errors.Is(err, supervisor.ErrStillStopping) {
		t.Fatalf("opening = %v, want ErrStillStopping", err)
	}
	if got := r.bridges.started.all(); len(got) != 2 {
		t.Fatalf("a refusal with no stop in progress tried the start %d times, want exactly 2 (one retry)", len(got))
	}
}
