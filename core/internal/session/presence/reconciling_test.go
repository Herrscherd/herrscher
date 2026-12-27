package presence

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func reconcileNow(t *testing.T, r *rig) {
	t.Helper()
	r.Reconcile(t.Context())
}

func TestReconcileOpensOnlyWhatIsNotArchived(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "running", "shelved")
	r.records.archive("shelved")

	reconcileNow(t, r)

	if !r.isLive("running") {
		t.Fatal("a recorded session should be live")
	}
	if r.isLive("shelved") {
		t.Fatal("an archived session must not be live")
	}
	if got := r.bridges.started.all(); !slices.Equal(got, []string{"running"}) {
		t.Fatalf("started bridges = %v, want only the one of the session that is not archived", got)
	}
}

func TestReconcileRetiresWhatShouldNoLongerRun(t *testing.T) {
	cases := map[string]func(*recordBook){
		"archived": func(records *recordBook) { records.archive("leaving") },
		"removed":  func(records *recordBook) { records.remove("leaving") },
	}
	for title, leave := range cases {
		t.Run(title, func(t *testing.T) {
			r := newRig(t)
			mustPut(r.records, "leaving")
			reconcileNow(t, r)
			if !r.isLive("leaving") {
				t.Fatal("the session should be live before it leaves")
			}
			if got := r.bridges.stopped.all(); len(got) != 0 {
				t.Fatalf("a recorded session must keep its bridge, stopped = %v", got)
			}

			leave(r.records)
			reconcileNow(t, r)

			requireLeft(t, r)
		})
	}
}

func requireLeft(t *testing.T, r *rig) {
	t.Helper()
	if r.isLive("leaving") {
		t.Fatal("the session stayed live")
	}
	if got := r.bridges.stopped.all(); !slices.Equal(got, []string{"leaving"}) {
		t.Fatalf("stopped bridges = %v, want the one of the session that left", got)
	}
	if want := []farewell{{session: "leaving"}}; !slices.Equal(r.around.closed, want) {
		t.Fatalf("closed sessions = %v, want %v", r.around.closed, want)
	}
}

func TestARenamedSessionIsClosedUnderItsOldNameAndOpenedUnderTheNew(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "before")
	reconcileNow(t, r)

	r.records.rename("before", "after")
	reconcileNow(t, r)

	if r.isLive("before") || !r.isLive("after") {
		t.Fatalf("live before = %v, after = %v, want only the new name", r.isLive("before"), r.isLive("after"))
	}
	if want := []farewell{{session: "before", renamedTo: "after"}}; !slices.Equal(r.around.closed, want) {
		t.Fatalf("closed sessions = %v, want %v", r.around.closed, want)
	}
}

func TestReconcileKeepsTheTokensOfTheSessionsThatRun(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "running", "shelved")
	r.records.archive("shelved")

	reconcileNow(t, r)

	kept := map[string]bool{"running": true, "shelved": false, "unknown": false}
	for name, want := range kept {
		if got := r.around.keeps(name); got != want {
			t.Errorf("tokens of %s kept = %v, want %v", name, got, want)
		}
	}
}

func TestSessionArchivedDuringReconcileStaysDown(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "a", "b")
	var first, second string
	r.bridges.start = func(sess supervisor.Session, _ time.Duration) error {
		if first != "" {
			return nil
		}
		first, second = sess.Name, "a"
		if sess.Name == "a" {
			second = "b"
		}
		r.records.archive(second)
		return nil
	}

	reconcileNow(t, r)

	if !r.isLive(first) {
		t.Fatalf("session %s, started first, is not live", first)
	}
	if r.isLive(second) {
		t.Fatalf("session %s was archived during reconcile yet came live", second)
	}
}

func stuckSessions(t *testing.T, r *rig, names ...string) {
	t.Helper()
	mustPut(r.records, names...)
	for _, name := range names {
		if err := r.openAlone(t.Context(), name); err != nil {
			t.Fatal(err)
		}
	}
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	r.bridges.stop = func(string) error {
		<-release
		return nil
	}
}

func assertAtMostOneGrace(t *testing.T, started time.Time) {
	t.Helper()
	if elapsed := time.Since(started); elapsed > rigGrace {
		t.Fatalf("three stuck bridges held the reconcile %v, want at most one grace (%v)", elapsed, rigGrace)
	}
}

func changeSomethingElse(t *testing.T, r *rig) {
	t.Helper()
	ran := false
	err := r.Reconciling(t.Context(), func(context.Context) error {
		ran = true
		return nil
	})
	if err != nil || !ran {
		t.Fatalf("the change ran = %v, err = %v", ran, err)
	}
}

func TestStuckBridgesOfArchivedSessionsShareOneGrace(t *testing.T) {
	operations := map[string]func(t *testing.T, r *rig){
		"reconcile":                  reconcileNow,
		"beside an unrelated change": changeSomethingElse,
	}
	for title, operate := range operations {
		t.Run(title, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := newRig(t)
				names := []string{"stuck-a", "stuck-b", "stuck-c"}
				stuckSessions(t, r, names...)
				for _, name := range names {
					r.records.archive(name)
				}

				started := time.Now()
				operate(t, r)
				assertAtMostOneGrace(t, started)
				for _, name := range names {
					if r.isLive(name) {
						t.Fatalf("archived session %s stayed live after reconcile", name)
					}
				}
			})
		})
	}
}

func TestSessionsArchivedDuringTheirStartShareOneGraceAndWarnOnceEach(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var warnings warntest.Buffer
		r := newRig(t, warningTo(&warnings))
		names := []string{"start-a", "start-b", "start-c"}
		stuckSessions(t, r, names...)
		r.bridges.start = func(sess supervisor.Session, _ time.Duration) error {
			r.records.archive(sess.Name)
			return nil
		}

		started := time.Now()
		batch := r.reconcile(t.Context())
		assertAtMostOneGrace(t, started)
		batch.await(r.Keeper)
		awaitWarningsQuiet(t, r.Keeper)

		out := warnings.String()
		if lines := strings.Count(out, "\n"); lines != len(names) {
			t.Fatalf("three stuck stops wrote %d overrun lines, want one per session (%d):\n%s", lines, len(names), out)
		}
		for _, name := range names {
			if r.isLive(name) {
				t.Fatalf("session %s archived during start stayed live", name)
			}
			if named := strings.Count(out, name); named != 1 {
				t.Fatalf("session %s named %d times in the overrun warnings, want 1:\n%s", name, named, out)
			}
		}
	})
}

func TestReconcilingReturnsOnlyAfterItsRetiredSessionExits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		mustPut(r.records, "retired")
		r.records.furnish = func(string) *testRoom { return lingeringRoom(exitHold) }
		r.bridges.start = func(supervisor.Session, time.Duration) error { return errBridgeRefusedStart }

		if err := r.Reconciling(t.Context(), func(context.Context) error { return nil }); err != nil {
			t.Fatalf("reconciling = %v, want nil: a refused start belongs to the reconcile, not to the change", err)
		}
		if !isClosed(r.records.lastRoom("retired").left) {
			t.Fatal("reconciling returned while the goroutine of a session it retired was still running")
		}
	})
}

func TestReconcilingReturnsTheErrorOfItsChangeAndStillReconciles(t *testing.T) {
	r := newRig(t)
	errChange := errors.New("the change failed")

	err := r.Reconciling(t.Context(), func(context.Context) error {
		mustPut(r.records, "added")
		return errChange
	})

	if !errors.Is(err, errChange) {
		t.Fatalf("reconciling = %v, want the error of its change", err)
	}
	if !r.isLive("added") {
		t.Fatal("a failed change left what it recorded out of what runs")
	}
}

func dispatchFree(r *rig) bool {
	if !r.dispatch.TryLock() {
		return false
	}
	r.dispatch.Unlock()
	return true
}

func TestReconcilingAndReconcileOpenUnderTheDispatchLock(t *testing.T) {
	operations := map[string]func(t *testing.T, r *rig){
		"reconcile": reconcileNow,
		"reconciling": func(t *testing.T, r *rig) {
			t.Helper()
			ran := false
			err := r.Reconciling(t.Context(), func(context.Context) error {
				ran = true
				if dispatchFree(r) {
					t.Error("a change ran without the dispatch lock: a concurrent reconcile could interleave with it")
				}
				return nil
			})
			if err != nil || !ran {
				t.Fatalf("the change ran = %v, err = %v", ran, err)
			}
		},
	}
	for title, operate := range operations {
		t.Run(title, func(t *testing.T) {
			r := newRig(t)
			mustPut(r.records, "resumed")
			r.bridges.start = func(supervisor.Session, time.Duration) error {
				if dispatchFree(r) {
					t.Error("a session was opened without the dispatch lock: another change could run during its opening")
				}
				return errBridgeRefusedStart
			}

			operate(t, r)

			if len(r.bridges.started.all()) == 0 {
				t.Fatal("the reconcile never opened the recorded session: the probe did not run")
			}
		})
	}
}

func TestReconcilingWaitOnTheDispatchLockEndsWithItsContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.dispatch.Lock()
		defer r.dispatch.Unlock()
		ctx, cancel := context.WithTimeout(t.Context(), exitHold)
		defer cancel()

		err := r.Reconciling(ctx, func(context.Context) error {
			t.Error("a change ran without holding the dispatch lock after its wait expired")
			return nil
		})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("reconciling behind the dispatch lock = %v, want context.DeadlineExceeded", err)
		}
	})
}

func TestRefusedSessionIsOpenedByTheNextReconcile(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "refused")
	r.bridges.start = func(supervisor.Session, time.Duration) error {
		if len(r.bridges.started.all()) == 1 {
			return supervisor.ErrStillStopping
		}
		return nil
	}

	if err := r.Resume("refused"); !errors.Is(err, supervisor.ErrStillStopping) {
		t.Fatalf("Resume = %v, want ErrStillStopping", err)
	}
	if r.isLive("refused") {
		t.Fatal("a refused resume left the session live")
	}
	reconcileNow(t, r)
	if !r.isLive("refused") {
		t.Fatal("the next reconcile did not bring the refused session back")
	}
	if got := r.bridges.started.all(); len(got) < 2 {
		t.Fatalf("starts = %d after reconcile, want the bridge relaunched (>= 2)", len(got))
	}
	if got := r.bridges.stopped.all(); len(got) != 0 {
		t.Fatalf("stopped bridges = %v, want none for a refused start", got)
	}
}

func requireRetiredAsUnreachable(t *testing.T, r *rig, told string) {
	t.Helper()
	if !strings.Contains(told, "failing") || !strings.Contains(told, errUnreachable.Error()) {
		t.Fatalf("the failure was not reported to the operator with its session: %q", told)
	}
	if r.isLive("failing") {
		t.Fatal("the session stayed live after it became unreachable")
	}
	if got := r.bridges.stopped.all(); len(got) != 1 {
		t.Fatalf("stops = %d after the failure, want the bridge retired once", len(got))
	}
}

func TestUnreachableSessionIsRetiredReportedAndOpenedByTheNextReconcile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var warnings warntest.Buffer
		r := newRig(t, warningTo(&warnings))
		mustPut(r.records, "failing")
		r.records.furnish = func(string) *testRoom {
			if len(r.records.opened("failing")) == 0 {
				return unreachableRoom(errUnreachable)
			}
			return newRoom()
		}

		if err := r.openBridgedAndAwait(t.Context(), "failing"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		requireRetiredAsUnreachable(t, r, warnings.String())

		reconcileNow(t, r)
		if !r.isLive("failing") {
			t.Fatal("reconcile did not bring the retired session back")
		}
		if got := r.bridges.started.all(); len(got) < 2 {
			t.Fatalf("starts = %d after reconcile, want the bridge relaunched (>= 2)", len(got))
		}
	})
}

func TestReconcileOpensNothingOnceClosed(t *testing.T) {
	var warnings warntest.Buffer
	r := newRig(t, warningTo(&warnings))
	mustPut(r.records, "alpha", "beta")
	r.StopLive()

	reconcileNow(t, r)

	if len(r.records.opened("alpha"))+len(r.records.opened("beta")) != 0 {
		t.Fatal("a closed keeper opened a session")
	}
	if warnings.String() != "" {
		t.Fatalf("a closed keeper warned of the sessions it does not start: %q", warnings.String())
	}
}
