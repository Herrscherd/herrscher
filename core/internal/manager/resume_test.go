package manager

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionResumeRunUnarchivesAndStarts(t *testing.T) {
	h, _, sup, wt, _, st := newTestHandler(t, "category")
	wt.path = t.TempDir()
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(localCtx(), args("name", "keep")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionArchiveRun(localCtx(), args("name", "keep")); err != nil {
		t.Fatalf("archive: %v", err)
	}
	sup.started = nil

	if _, err := h.sessionResumeRun(localCtx(), args("name", "keep")); err != nil {
		t.Fatalf("resume: %v", err)
	}
	sess, ok := st.FindSession("keep")
	if !ok {
		t.Fatalf("resume must keep the row")
	}
	if sess.Archived {
		t.Fatalf("resume must clear Archived")
	}
	if len(sup.started) == 0 {
		t.Fatalf("resume must start the supervised child")
	}
}

func TestSessionResumeRunUnknownSessionErrors(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "category")
	if _, err := h.sessionResumeRun(localCtx(), args("name", "ghost")); err == nil {
		t.Fatalf("expected error resuming an unknown session")
	}
}

type slotHosts struct {
	*fakeHosts

	st    *state.State
	limit int
}

func (f *slotHosts) Ready(_ context.Context, name string) (*state.HostSlot, error) {
	return f.st.ReserveHostSlot(name, f.limit)
}

func (f *slotHosts) CheckAccount(context.Context, string, string, string) error { return nil }

func (f *slotHosts) ReadyForSession(ctx context.Context, name, _, _ string) (*state.HostSlot, error) {
	return f.Ready(ctx, name)
}

func TestResumeOfAnArchivedSessionTakesAPlaceOnItsHost(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "live", Host: "build1"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "parked", Host: "build1", Archived: true}, nil); err != nil {
		t.Fatal(err)
	}
	h.SetHosts(&slotHosts{fakeHosts: &fakeHosts{name: "build1"}, st: st, limit: 1})
	sup.started = nil

	if _, err := h.sessionResumeRun(localCtx(), args("name", "parked")); !errors.Is(err, fleet.ErrFull) {
		t.Fatalf("a resume onto a full host must be refused, got %v", err)
	}
	if sess, _ := st.FindSession("parked"); !sess.Archived {
		t.Fatal("a refused resume must leave the session archived")
	}
	if len(sup.started) != 0 {
		t.Fatalf("a refused resume must not start the child, started %v", sup.started)
	}
	if got := st.SessionsOn("build1"); got != 1 {
		t.Fatalf("a refused resume must take no place, live sessions %d", got)
	}
}

func TestResumeOfALiveSessionTakesNoNewPlace(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "live", Host: "build1"}, nil); err != nil {
		t.Fatal(err)
	}
	h.SetHosts(&slotHosts{fakeHosts: &fakeHosts{name: "build1"}, st: st, limit: 1})
	if _, err := h.sessionResumeRun(localCtx(), args("name", "live")); err != nil {
		t.Fatalf("resuming a live session holds the place it already has: %v", err)
	}
}

func TestResumeOfAnArchivedSessionWithRoomGoesLive(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "parked", Host: "build1", Archived: true}, nil); err != nil {
		t.Fatal(err)
	}
	h.SetHosts(&slotHosts{fakeHosts: &fakeHosts{name: "build1"}, st: st, limit: 1})
	if _, err := h.sessionResumeRun(localCtx(), args("name", "parked")); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if sess, _ := st.FindSession("parked"); sess.Archived {
		t.Fatal("the resumed session must be live")
	}
	if got := st.SessionsOn("build1"); got != 1 || len(sup.started) == 0 {
		t.Fatalf("the resumed session holds one place and starts, got places %d, started %v", got, sup.started)
	}
}
