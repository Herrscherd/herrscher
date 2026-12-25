package host

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func goneFolderState(t *testing.T) *state.State {
	t.Helper()
	gone := filepath.Join(t.TempDir(), "gone")
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "gone", ChannelID: "c1", Incarnation: "gone", Worktree: gone}, nil); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestAReconcileDoesNotStartASessionWhoseFolderIsGone(t *testing.T) {
	st := goneFolderState(t)
	var starts []string
	h := closeTestHub(t, st, unsavedRemoval(st), &starts)

	h.reconcile(t.Context())

	if len(starts) != 0 || h.isLive("gone") {
		t.Fatalf("starts = %v, want no bridge for a session whose folder is gone", starts)
	}
	sess, _ := st.FindSession("gone")
	if sess.PausedReason != pause.WorkdirGone {
		t.Fatalf("PausedReason = %q, want the session paused for its missing folder", sess.PausedReason)
	}
}

func TestResumeAndRestartRefuseASessionWhoseFolderIsGone(t *testing.T) {
	st := goneFolderState(t)
	var starts []string
	h := closeTestHub(t, st, unsavedRemoval(st), &starts)

	if err := h.Resume("gone"); !errors.Is(err, errSessionWorkdirGone) {
		t.Fatalf("Resume = %v, want errSessionWorkdirGone", err)
	}
	if err := h.RestartWithResume("gone", "token"); !errors.Is(err, errSessionWorkdirGone) {
		t.Fatalf("RestartWithResume = %v, want errSessionWorkdirGone", err)
	}
	if len(starts) != 0 || h.isLive("gone") {
		t.Fatalf("a reprise started %v although the folder is gone", starts)
	}
}

func TestAFolderGonePauseDoesNotOverwriteABudgetPause(t *testing.T) {
	st := goneFolderState(t)
	if err := st.SetPausedReason("gone", pause.Cost); err != nil {
		t.Fatal(err)
	}
	var starts []string
	h := closeTestHub(t, st, unsavedRemoval(st), &starts)

	h.reconcile(t.Context())

	sess, _ := st.FindSession("gone")
	if sess.PausedReason != pause.Cost {
		t.Fatalf("PausedReason = %q, want the budget pause kept while the folder is gone", sess.PausedReason)
	}
	if err := os.MkdirAll(sess.Worktree, 0o755); err != nil {
		t.Fatal(err)
	}
	h.reconcile(t.Context())
	sess, _ = st.FindSession("gone")
	if sess.PausedReason != pause.Cost {
		t.Fatalf("PausedReason = %q after the folder came back, want the budget pause kept", sess.PausedReason)
	}
}

func TestAFolderBackLiftsOnlyItsOwnPauseAndStartsTheSession(t *testing.T) {
	st := goneFolderState(t)
	var starts []string
	h := closeTestHub(t, st, unsavedRemoval(st), &starts)
	h.reconcile(t.Context())
	sess, _ := st.FindSession("gone")
	if sess.PausedReason != pause.WorkdirGone {
		t.Fatalf("PausedReason = %q, want workdir_missing while the folder is gone", sess.PausedReason)
	}
	if err := os.MkdirAll(sess.Worktree, 0o755); err != nil {
		t.Fatal(err)
	}

	h.reconcile(t.Context())

	sess, _ = st.FindSession("gone")
	if sess.PausedReason != 0 {
		t.Fatalf("PausedReason = %q after the folder came back, want the folder pause lifted", sess.PausedReason)
	}
	if len(starts) != 1 {
		t.Fatalf("starts = %v, want the session started once its folder is back", starts)
	}
}

func TestAStaleFolderSnapshotDoesNotClearABudgetPause(t *testing.T) {
	st := goneFolderState(t)
	sess, _ := st.FindSession("gone")
	if err := os.MkdirAll(sess.Worktree, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := st.SetPausedReason("gone", pause.Cost); err != nil {
		t.Fatal(err)
	}
	var starts []string
	h := closeTestHub(t, st, unsavedRemoval(st), &starts)
	stale := sess
	stale.PausedReason = pause.WorkdirGone

	if err := h.admitWorkdir(stale); err != nil {
		t.Fatalf("admitWorkdir = %v, want nil for a folder that is back", err)
	}
	current, _ := st.FindSession("gone")
	if current.PausedReason != pause.Cost {
		t.Fatalf("PausedReason = %q, want the budget pause kept against a stale folder snapshot", current.PausedReason)
	}
}
