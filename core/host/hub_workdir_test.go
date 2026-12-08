package host

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func goneFolderState(t *testing.T) *state.State {
	t.Helper()
	gone := filepath.Join(t.TempDir(), "gone")
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSession(state.Session{Name: "gone", ChannelID: "c1", Incarnation: "gone", Worktree: gone}); err != nil {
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
	if sess.PausedReason != state.PausedWorkdirGone {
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
