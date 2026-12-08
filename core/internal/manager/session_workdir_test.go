package manager

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

type scriptedCloseGuard struct {
	unrecorded bool
	refuse     error
}

func (g scriptedCloseGuard) BeginClose(string) func(error) { return func(error) {} }

func (g scriptedCloseGuard) Unrecorded(string) bool { return g.unrecorded }

func (g scriptedCloseGuard) RefuseResume(string) error { return g.refuse }

func archivedSessionWithFolder(t *testing.T, name string) (*Handler, *fakeSup, *state.State, string) {
	t.Helper()
	h, _, sup, wt, _, st := newTestHandler(t, "category")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	wt.path = dir
	if _, err := h.sessionCreateRun(context.Background(), args("name", name)); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionArchiveRun(context.Background(), args("name", name)); err != nil {
		t.Fatalf("archive: %v", err)
	}
	sup.started = nil
	return h, sup, st, dir
}

func TestACloseOfAnUnrecordedSessionIsNotRelaunchedAfterItsRemovalFails(t *testing.T) {
	h, _, sup, wt, _, _ := newTestHandler(t, "category")
	if err := h.st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(context.Background(), args("name", "keep")); err != nil {
		t.Fatal(err)
	}
	wt.removeErr = errors.New("removal refused")
	sup.started = nil
	ctx := WithCloseGuard(context.Background(), scriptedCloseGuard{unrecorded: true})

	if _, err := h.sessionCloseRun(ctx, args("name", "keep")); err == nil {
		t.Fatal("close must fail when the removal fails")
	}
	if len(sup.started) != 0 {
		t.Fatalf("started = %v, want an unrecorded session kept down after its close failed", sup.started)
	}
}

func TestACloseOfARecordedSessionIsRelaunchedAfterItsRemovalFails(t *testing.T) {
	h, _, sup, wt, _, _ := newTestHandler(t, "category")
	if err := h.st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(context.Background(), args("name", "keep")); err != nil {
		t.Fatal(err)
	}
	wt.removeErr = errors.New("removal refused")
	sup.started = nil
	ctx := WithCloseGuard(context.Background(), scriptedCloseGuard{unrecorded: false})

	if _, err := h.sessionCloseRun(ctx, args("name", "keep")); err == nil {
		t.Fatal("close must fail when the removal fails")
	}
	if len(sup.started) != 1 {
		t.Fatalf("started = %v, want a recorded session started back after its close failed", sup.started)
	}
}

func TestAResumeIsRefusedWhileItsCloseIsUnrecorded(t *testing.T) {
	h, sup, _, _ := archivedSessionWithFolder(t, "keep")
	refusal := errors.New("close unrecorded")
	ctx := WithCloseGuard(context.Background(), scriptedCloseGuard{refuse: refusal})

	if _, err := h.sessionResumeRun(ctx, args("name", "keep")); !errors.Is(err, refusal) {
		t.Fatalf("resume = %v, want the close guard refusal", err)
	}
	if len(sup.started) != 0 {
		t.Fatalf("started = %v, want no start while the close is unrecorded", sup.started)
	}
}

func TestAResumeRefusesASessionWhoseFolderIsGone(t *testing.T) {
	h, sup, st, dir := archivedSessionWithFolder(t, "keep")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionResumeRun(context.Background(), args("name", "keep")); !errors.Is(err, ErrSessionWorkdirGone) {
		t.Fatalf("resume = %v, want ErrSessionWorkdirGone", err)
	}
	if len(sup.started) != 0 {
		t.Fatalf("started = %v, want no bridge for a folder that is gone", sup.started)
	}
	sess, _ := st.FindSession("keep")
	if sess.PausedReason != state.PausedWorkdirGone {
		t.Fatalf("PausedReason = %q, want the pause persisted for the missing folder", sess.PausedReason)
	}
}

func TestAResumeClearsAStalePauseWhenTheFolderIsBack(t *testing.T) {
	h, _, st, _ := archivedSessionWithFolder(t, "keep")
	if err := st.SetPausedReason("keep", state.PausedWorkdirGone); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionResumeRun(context.Background(), args("name", "keep")); err != nil {
		t.Fatalf("resume: %v", err)
	}
	sess, _ := st.FindSession("keep")
	if sess.PausedReason != "" {
		t.Fatalf("PausedReason = %q, want the stale folder pause cleared", sess.PausedReason)
	}
}

func TestARenameOfAnUnrecordedSessionDoesNotRelaunchIt(t *testing.T) {
	for _, tc := range []struct {
		name       string
		unrecorded bool
		want       int
	}{
		{name: "unrecorded stays down", unrecorded: true, want: 0},
		{name: "recorded is started again", unrecorded: false, want: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _, sup, _, _, st := newTestHandler(t, "category")
			if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
				t.Fatal(err)
			}
			if _, err := h.sessionCreateRun(context.Background(), args("name", "keep")); err != nil {
				t.Fatal(err)
			}
			sup.started = nil
			ctx := WithCloseGuard(context.Background(), scriptedCloseGuard{unrecorded: tc.unrecorded})

			if _, err := h.sessionRenameRun(ctx, args("name", "keep", "to", "moved")); err != nil {
				t.Fatalf("rename: %v", err)
			}
			if len(sup.started) != tc.want {
				t.Fatalf("started = %v, want %d start(s) after the rename", sup.started, tc.want)
			}
		})
	}
}
