package manager

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

type scriptedCloseGuard struct {
	unrecorded bool
	refuse     error
}

func (g scriptedCloseGuard) BeginClose(string) func(error) { return func(error) {} }

func (g scriptedCloseGuard) Unrecorded(string) bool { return g.unrecorded }

func (g scriptedCloseGuard) RefuseResume(string) error { return g.refuse }

func archivedSessionWithFolder(t *testing.T) (*Handler, *fakeSup, *state.State, string) {
	t.Helper()
	h, _, sup, wt, _, st := newTestHandler(t, "category")
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	wt.path = dir
	if _, err := h.sessionCreateRun(localCtx(), args("name", "keep")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionArchiveRun(localCtx(), args("name", "keep")); err != nil {
		t.Fatalf("archive: %v", err)
	}
	sup.started = nil
	return h, sup, st, dir
}

func TestACloseOfAnUnrecordedSessionIsNotRelaunchedAfterItsRemovalFails(t *testing.T) {
	h, _, sup, wt, _, _ := newTestHandler(t, "category")
	if err := h.st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "keep")); err != nil {
		t.Fatal(err)
	}
	wt.removeErr = errors.New("removal refused")
	sup.started = nil
	ctx := WithCloseGuard(localCtx(), scriptedCloseGuard{unrecorded: true})

	if _, err := h.sessionCloseRun(ctx, args("name", "keep")); err == nil {
		t.Fatal("close must fail when the removal fails")
	}
	if len(sup.started) != 0 {
		t.Fatalf("started = %v, want an unrecorded session kept down after its close failed", sup.started)
	}
}

func TestACloseOfARecordedSessionIsRelaunchedAfterItsRemovalFails(t *testing.T) {
	h, _, sup, wt, _, _ := newTestHandler(t, "category")
	if err := h.st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "keep")); err != nil {
		t.Fatal(err)
	}
	wt.removeErr = errors.New("removal refused")
	sup.started = nil
	ctx := WithCloseGuard(localCtx(), scriptedCloseGuard{unrecorded: false})

	if _, err := h.sessionCloseRun(ctx, args("name", "keep")); err == nil {
		t.Fatal("close must fail when the removal fails")
	}
	if len(sup.started) != 1 {
		t.Fatalf("started = %v, want a recorded session started back after its close failed", sup.started)
	}
}

func TestAResumeIsRefusedWhileItsCloseIsUnrecorded(t *testing.T) {
	h, sup, _, _ := archivedSessionWithFolder(t)
	refusal := errors.New("close unrecorded")
	ctx := WithCloseGuard(localCtx(), scriptedCloseGuard{refuse: refusal})

	if _, err := h.sessionResumeRun(ctx, args("name", "keep")); !errors.Is(err, refusal) {
		t.Fatalf("resume = %v, want the close guard refusal", err)
	}
	if len(sup.started) != 0 {
		t.Fatalf("started = %v, want no start while the close is unrecorded", sup.started)
	}
}

func TestAResumeRefusesASessionWhoseFolderIsGone(t *testing.T) {
	h, sup, st, dir := archivedSessionWithFolder(t)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionResumeRun(localCtx(), args("name", "keep")); !errors.Is(err, ErrSessionWorkdirGone) {
		t.Fatalf("resume = %v, want ErrSessionWorkdirGone", err)
	}
	if len(sup.started) != 0 {
		t.Fatalf("started = %v, want no bridge for a folder that is gone", sup.started)
	}
	sess, _ := st.FindSession("keep")
	if sess.PausedReason != pause.WorkdirGone {
		t.Fatalf("PausedReason = %q, want the pause persisted for the missing folder", sess.PausedReason)
	}
}

func TestAResumeClearsAStalePauseWhenTheFolderIsBack(t *testing.T) {
	h, _, st, _ := archivedSessionWithFolder(t)
	if err := st.SetPausedReason("keep", pause.WorkdirGone); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionResumeRun(localCtx(), args("name", "keep")); err != nil {
		t.Fatalf("resume: %v", err)
	}
	sess, _ := st.FindSession("keep")
	if sess.PausedReason != 0 {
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
			if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
				t.Fatal(err)
			}
			if _, err := h.sessionCreateRun(localCtx(), args("name", "keep")); err != nil {
				t.Fatal(err)
			}
			sup.started = nil
			ctx := WithCloseGuard(localCtx(), scriptedCloseGuard{unrecorded: tc.unrecorded})

			if _, err := h.sessionRenameRun(ctx, args("name", "keep", "to", "moved")); err != nil {
				t.Fatalf("rename: %v", err)
			}
			if len(sup.started) != tc.want {
				t.Fatalf("started = %v, want %d start(s) after the rename", sup.started, tc.want)
			}
		})
	}
}

func TestAResumeRefusedForAGoneFolderKeepsABudgetPause(t *testing.T) {
	h, sup, st, dir := archivedSessionWithFolder(t)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := st.SetPausedReason("keep", pause.Cost); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionResumeRun(localCtx(), args("name", "keep")); !errors.Is(err, ErrSessionWorkdirGone) {
		t.Fatalf("resume = %v, want ErrSessionWorkdirGone", err)
	}
	if len(sup.started) != 0 {
		t.Fatalf("started = %v, want no bridge for a folder that is gone", sup.started)
	}
	sess, _ := st.FindSession("keep")
	if sess.PausedReason != pause.Cost {
		t.Fatalf("PausedReason = %q, want the budget pause kept over the folder pause", sess.PausedReason)
	}
}

func failedRenameStarts(t *testing.T, unrecorded bool) int {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(path)
	st.InstanceID = testInstance
	st.Home = home.Ref{ID: "cat1", Type: "category"}
	sup := &fakeSup{}
	wt := &fakeWT{path: t.TempDir(), scratchBase: t.TempDir()}
	h := NewHandler(clitext.NewMessages(), homesOf(home.Needs{Home: &fakeChannelAdmin{channelKind: "category"}}), sup, wt, &fakeForge{}, agent.NewStore(t.TempDir()), st, nil, noCallGated("agent exposes no permission hook"), t.TempDir(), []string{"chat"}, registrySource(st), transcripts.NewCache(quietLog()))
	launchWorld(h)
	if _, err := h.sessionCreateRun(localCtx(), args("name", "keep")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	sup.started = nil
	ctx := WithCloseGuard(localCtx(), scriptedCloseGuard{unrecorded: unrecorded})
	if _, err := h.sessionRenameRun(ctx, args("name", "keep", "to", "moved")); err == nil {
		t.Fatal("rename must fail when the state cannot be saved")
	}
	return len(sup.started)
}

func TestARenameThatFailsToPersistDoesNotRelaunchAnUnrecordedSession(t *testing.T) {
	if got := failedRenameStarts(t, true); got != 0 {
		t.Fatalf("started %d bridge(s) after the failed rename of an unrecorded close, want 0", got)
	}
	if got := failedRenameStarts(t, false); got != 1 {
		t.Fatalf("started %d bridge(s) after the failed rename of a recorded close, want 1", got)
	}
}

func TestAStaleFolderSnapshotDoesNotClearABudgetPauseAtAdmission(t *testing.T) {
	h, _, st, _ := archivedSessionWithFolder(t)
	if err := st.SetPausedReason("keep", pause.Cost); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("keep")
	stale := sess
	stale.PausedReason = pause.WorkdirGone

	if err := h.admitWorkdir(stale); err != nil {
		t.Fatalf("admitWorkdir = %v, want nil for a folder that is back", err)
	}
	current, _ := st.FindSession("keep")
	if current.PausedReason != pause.Cost {
		t.Fatalf("PausedReason = %q, want the budget pause kept against a stale folder snapshot", current.PausedReason)
	}
}
