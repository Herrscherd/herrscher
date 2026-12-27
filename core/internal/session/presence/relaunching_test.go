package presence

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func stoppingUntil(settled <-chan struct{}) func(string) <-chan struct{} {
	return func(string) <-chan struct{} {
		if isClosed(settled) {
			return nil
		}
		return settled
	}
}

func TestAStartRefusedByAnOldBridgeOpensNothing(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "refused")
	never := make(chan struct{})
	t.Cleanup(func() { close(never) })
	r.bridges.stopping = stoppingUntil(never)

	if err := r.openPersisting(t.Context(), "refused", persisted); !errors.Is(err, supervisor.ErrStillStopping) {
		t.Fatalf("opening = %v, want ErrStillStopping", err)
	}
	if got := r.records.opened("refused"); len(got) != 0 {
		t.Fatalf("a refused start opened %d room(s), want none", len(got))
	}
	if got := r.bridges.started.all(); len(got) != 0 {
		t.Fatalf("a refused start launched %v, want no bridge", got)
	}
	if r.isLive("refused") {
		t.Fatal("a refused start marked the session live")
	}
}

func TestARefusedSessionIsToldOnlyWhenItsStateChanges(t *testing.T) {
	var warnings warntest.Buffer
	r := newRig(t, warningTo(&warnings))
	mustPut(r.records, "journaled")
	refusing := true
	r.bridges.start = func(supervisor.Session, time.Duration) error {
		if refusing {
			return errBridgeRefusedStart
		}
		return nil
	}

	for range 3 {
		reconcileNow(t, r)
	}
	awaitWarningsQuiet(t, r.Keeper)
	if told := strings.Count(warnings.String(), `"journaled"`); told != 1 {
		t.Fatalf("three refused starts told the session %d times, want 1:\n%s", told, warnings.String())
	}

	refusing = false
	reconcileNow(t, r)
	reconcileNow(t, r)
	awaitWarningsQuiet(t, r.Keeper)
	if told := strings.Count(warnings.String(), `"journaled"`); told != 2 {
		t.Fatalf("the recovery told the session %d times in all, want 2, the refusal then the recovery:\n%s", told, warnings.String())
	}
	if !r.isLive("journaled") {
		t.Fatal("the session did not come live once its start stopped being refused")
	}
}

func TestARefusalDoesNotCarryOverToAReplacementSession(t *testing.T) {
	var warnings warntest.Buffer
	r := newRig(t, warningTo(&warnings))
	mustPut(r.records, "replaced")
	r.bridges.start = func(supervisor.Session, time.Duration) error { return errBridgeRefusedStart }

	reconcileNow(t, r)
	r.records.change("replaced", func(sess *Session) { sess.Incarnation = "second" })
	reconcileNow(t, r)
	awaitWarningsQuiet(t, r.Keeper)

	if told := strings.Count(warnings.String(), `"replaced"`); told != 2 {
		t.Fatalf("the refusal of a new session under a reused name was told %d times, want 2:\n%s", told, warnings.String())
	}
}

func TestARemovedSessionDropsItsRefusal(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "gone", "shelved")
	r.bridges.start = func(supervisor.Session, time.Duration) error { return errBridgeRefusedStart }
	reconcileNow(t, r)

	r.records.remove("gone")
	r.records.archive("shelved")
	reconcileNow(t, r)

	r.lifecycle.Lock()
	defer r.lifecycle.Unlock()
	if _, kept := r.refused["gone"]; kept {
		t.Fatal("the refusal of a removed session was kept")
	}
	if _, kept := r.refused["shelved"]; !kept {
		t.Fatal("the refusal of an archived session was dropped, it would be told again")
	}
}

func TestARefusedSessionComesLiveWhenItsOldBridgeSettles(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "relaunched")
	settled := make(chan struct{})
	r.bridges.stopping = stoppingUntil(settled)

	reconcileNow(t, r)
	if r.isLive("relaunched") {
		t.Fatal("the session went live while its old bridge was still stopping")
	}

	close(settled)
	awaitDone(t, r.relaunches.Settled(), "the relaunch of the refused session never finished")
	if !r.isLive("relaunched") {
		t.Fatal("the refused session did not come live after its old bridge settled")
	}
}

func TestARefusedSessionIsNotRelaunchedOnceStopped(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "closed")
	settled := make(chan struct{})
	r.bridges.stopping = stoppingUntil(settled)

	reconcileNow(t, r)
	r.StopLive()
	close(settled)
	awaitDone(t, r.relaunches.Settled(), "the relaunch of the refused session never finished")

	if r.isLive("closed") || len(r.records.opened("closed")) != 0 {
		t.Fatal("a session refused before the stop was relaunched after it")
	}
}

func TestAResumeDuringAnUnreachableRetirementKeepsItsBridge(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "resumed")
	first := newRoom()
	r.records.furnish = func(string) *testRoom {
		if len(r.records.opened("resumed")) == 0 {
			return first
		}
		return newRoom()
	}
	var running, resuming atomic.Bool
	r.bridges.start = func(supervisor.Session, time.Duration) error {
		running.Store(true)
		return nil
	}
	resumed := make(chan error, 1)
	r.bridges.stop = func(string) error {
		if resuming.CompareAndSwap(false, true) {
			go func() { resumed <- r.Resume("resumed") }()
			time.Sleep(exitHold)
		}
		running.Store(false)
		return nil
	}
	if err := r.openBridgedAndAwait(t.Context(), "resumed"); err != nil {
		t.Fatal(err)
	}

	first.unreachable <- errUnreachable

	select {
	case err := <-resumed:
		if err != nil {
			t.Fatalf("Resume during the retirement = %v", err)
		}
	case <-time.After(waitGuard):
		t.Fatal("the resume launched during the retirement never returned")
	}
	if !r.isLive("resumed") || !running.Load() {
		t.Fatalf("after the resume, live = %v and bridge running = %v, want both", r.isLive("resumed"), running.Load())
	}
}

func TestAStaleUnreachableRoomLeavesTheReplacementLive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var warnings warntest.Buffer
		r := newRig(t, warningTo(&warnings))
		openAll(t, r, "replaced")

		r.acceptFailed("replaced", make(chan struct{}), errUnreachable)
		awaitWarningsQuiet(t, r.Keeper)

		if !r.isLive("replaced") {
			t.Fatal("the failure of an older incarnation retired its replacement")
		}
		if warnings.String() != "" {
			t.Fatalf("the failure of an older incarnation was told: %q", warnings.String())
		}
	})
}

func TestANormalEndTellsNothing(t *testing.T) {
	var warnings warntest.Buffer
	r := newRig(t, warningTo(&warnings))
	openAll(t, r, "retired", "stopped")

	r.retire("retired")
	r.StopLive()
	r.Close()

	if warnings.String() != "" {
		t.Fatalf("a normal end was told to the operator: %q", warnings.String())
	}
}
