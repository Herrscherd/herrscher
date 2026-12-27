package presence

import (
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
)

func closedWithoutRecord(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	mustPut(r.records, "kept")
	r.BeginClose("kept")(lifecycle.ErrCloseUnsaved)
	return r
}

func assertStaysDown(t *testing.T, r *rig, name string) {
	t.Helper()
	reconcileNow(t, r)
	if !r.Unrecorded(name) {
		t.Fatalf("the unrecorded close of %s was forgotten", name)
	}
	assertRefusedReprises(t, r, name, ErrCloseUnrecorded)
	if err := r.RefuseResume(name); !errors.Is(err, ErrCloseUnrecorded) {
		t.Fatalf("RefuseResume = %v, want ErrCloseUnrecorded", err)
	}
}

func TestASessionWhoseCloseWasNotRecordedStaysDown(t *testing.T) {
	cases := map[string]struct {
		change func(r *rig)
		now    string
	}{
		"left as is": {change: func(*rig) {}, now: "kept"},
		"closed again without success": {now: "kept", change: func(r *rig) {
			r.BeginClose("kept")(errors.New("the folder has unsaved work"))
		}},
		"renamed": {now: "moved", change: func(r *rig) {
			r.records.rename("kept", "moved")
			r.Renamed("kept", "moved")
		}},
		"renamed and renamed back": {now: "kept", change: func(r *rig) {
			r.records.rename("kept", "moved")
			r.Renamed("kept", "moved")
			r.records.rename("moved", "kept")
			r.Renamed("moved", "kept")
		}},
	}
	for title, after := range cases {
		t.Run(title, func(t *testing.T) {
			r := closedWithoutRecord(t)
			after.change(r)
			assertStaysDown(t, r, after.now)
		})
	}
}

func TestAnArchivedThenUnarchivedSessionStaysDownAfterAnUnrecordedClose(t *testing.T) {
	r := closedWithoutRecord(t)
	r.records.archive("kept")
	reconcileNow(t, r)
	if !r.Unrecorded("kept") {
		t.Fatal("the unrecorded close was forgotten while the session is archived")
	}
	r.records.unarchive("kept")

	assertStaysDown(t, r, "kept")
}

func TestASessionThatReplacesAnUnrecordedCloseStarts(t *testing.T) {
	r := closedWithoutRecord(t)
	r.records.change("kept", func(sess *Session) { sess.Incarnation = "second" })

	reconcileNow(t, r)

	if !r.isLive("kept") {
		t.Fatal("the close of another incarnation still blocks the session")
	}
	r.records.change("kept", func(sess *Session) { sess.Incarnation = "first-kept" })
	if r.Unrecorded("kept") {
		t.Fatal("the stale mark was kept")
	}
}

func TestASessionBeingClosedIsNeitherResumedNorRelaunched(t *testing.T) {
	r := newRig(t)
	mustPut(r.records, "closing")
	settle := r.BeginClose("closing")

	assertRefusedReprises(t, r, "closing", ErrCloseInProgress)
	if _, err := r.relaunch(t.Context(), "closing"); err != nil {
		t.Fatalf("relaunch during the close = %v, want it skipped", err)
	}
	reconcileNow(t, r)
	if started := r.bridges.started.all(); len(started) != 0 {
		t.Fatalf("started bridges = %v while the close was running", started)
	}
	if r.Unrecorded("closing") {
		t.Fatal("a close still running is told unrecorded")
	}

	settle(nil)
	if err := r.RefuseResume("closing"); err != nil {
		t.Fatalf("RefuseResume after the close settled = %v", err)
	}
}

func TestACloseHoldsThePushesAndTheBacklogOfItsSession(t *testing.T) {
	errDirty := errors.New("the folder has unsaved work")
	cases := map[string]struct {
		outcome  error
		unsealed []string
	}{
		"closed":  {},
		"refused": {outcome: errDirty, unsealed: []string{"closing"}},
	}
	for title, c := range cases {
		t.Run(title, func(t *testing.T) {
			r := newRig(t)
			mustPut(r.records, "closing")

			settle := r.BeginClose("closing")
			if held, sealed := r.around.held.all(), r.around.sealed.all(); len(held) != 1 || len(sealed) != 1 {
				t.Fatalf("held = %v, sealed = %v, want the closing session once in each", held, sealed)
			}
			if got := r.around.unheld.all(); len(got) != 0 {
				t.Fatalf("the pushes were let go before the close settled: %v", got)
			}

			settle(c.outcome)
			if got := r.around.unheld.all(); !slices.Equal(got, []string{"closing"}) {
				t.Fatalf("pushes let go = %v, want the closing session", got)
			}
			if got := r.around.unsealed.all(); !slices.Equal(got, c.unsealed) {
				t.Fatalf("backlogs reopened = %v, want %v", got, c.unsealed)
			}
		})
	}
}
