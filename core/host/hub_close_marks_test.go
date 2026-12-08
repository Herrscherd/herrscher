package host

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func unsavedRemoval(st *state.State) func(string) error {
	return func(name string) error {
		return fmt.Errorf("%w: %w", manager.ErrSessionCloseUnsaved, st.RemoveSession(name))
	}
}

func restoreStateDir(t *testing.T, statePath string) {
	t.Helper()
	if err := os.Chmod(filepath.Dir(statePath), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestACloseFromTheCommandLineKeepsTheBridgeDownThroughReconcile(t *testing.T) {
	path, st := keptSessionState(t)
	unwritableStateDir(t, path)
	var starts []string
	h := closeTestHub(t, st, unsavedRemoval(st), &starts)

	if _, err := h.dispatchAuthorized(t.Context(), []string{nsSession, "close", "--name", "kept"}); !errors.Is(err, manager.ErrSessionCloseUnsaved) {
		t.Fatalf("dispatchAuthorized = %v, want ErrSessionCloseUnsaved", err)
	}
	h.reconcile(t.Context())

	if len(starts) != 0 {
		t.Fatalf("the bridge of %v was started although its close was not saved", starts)
	}
}

func TestACloseWhileRelaunchingDoesNotReviveTheSessionBeforeItsCloseIsSettled(t *testing.T) {
	path, st := keptSessionState(t)
	unwritableStateDir(t, path)
	var starts []string
	var h *hub
	h = closeTestHub(t, st, func(name string) error {
		if _, err := h.relaunchLocked(t.Context(), name); err != nil {
			t.Errorf("relaunch during the close: %v", err)
		}
		if len(starts) != 0 {
			t.Errorf("the bridge of %v was started while its close was running", starts)
		}
		return unsavedRemoval(st)(name)
	}, &starts)

	if _, err := h.Close(t.Context(), "kept", false); !errors.Is(err, manager.ErrSessionCloseUnsaved) {
		t.Fatalf("Close = %v, want ErrSessionCloseUnsaved", err)
	}
}

func TestAFailedCloseAfterAnUnsavedOneLetsTheSessionComeBack(t *testing.T) {
	path, st := keptSessionState(t)
	unwritableStateDir(t, path)
	var starts []string
	attempts := 0
	h := closeTestHub(t, st, func(name string) error {
		attempts++
		if attempts == 1 {
			return unsavedRemoval(st)(name)
		}
		return errors.New("worktree is dirty")
	}, &starts)

	if _, err := h.Close(t.Context(), "kept", false); !errors.Is(err, manager.ErrSessionCloseUnsaved) {
		t.Fatalf("first Close = %v, want ErrSessionCloseUnsaved", err)
	}
	if _, err := h.Close(t.Context(), "kept", false); err == nil {
		t.Fatal("second Close succeeded, want its refusal")
	}

	if len(starts) != 1 || starts[0] != "kept" {
		t.Fatalf("starts = %v, want the session started back once a close failed before its removal", starts)
	}
}

func TestResumeRefusesASessionWhoseCloseWasNotRecorded(t *testing.T) {
	path, st := keptSessionState(t)
	unwritableStateDir(t, path)
	var starts []string
	h := closeTestHub(t, st, unsavedRemoval(st), &starts)
	if _, err := h.Close(t.Context(), "kept", false); !errors.Is(err, manager.ErrSessionCloseUnsaved) {
		t.Fatalf("Close = %v, want ErrSessionCloseUnsaved", err)
	}

	if err := h.Resume("kept"); !errors.Is(err, errSessionCloseUnrecorded) {
		t.Fatalf("Resume = %v, want errSessionCloseUnrecorded", err)
	}
	if len(starts) != 0 || h.isLive("kept") {
		t.Fatalf("Resume started %v although its close was not recorded", starts)
	}
}

func TestRestartWithResumeRefusesASessionWhoseCloseWasNotRecorded(t *testing.T) {
	path, st := keptSessionState(t)
	unwritableStateDir(t, path)
	var starts []string
	h := closeTestHub(t, st, unsavedRemoval(st), &starts)
	if _, err := h.Close(t.Context(), "kept", false); !errors.Is(err, manager.ErrSessionCloseUnsaved) {
		t.Fatalf("Close = %v, want ErrSessionCloseUnsaved", err)
	}

	if err := h.RestartWithResume("kept", "token"); !errors.Is(err, errSessionCloseUnrecorded) {
		t.Fatalf("RestartWithResume = %v, want errSessionCloseUnrecorded", err)
	}
	if len(starts) != 0 || h.isLive("kept") {
		t.Fatalf("RestartWithResume started %v although its close was not recorded", starts)
	}
}

func TestAnArchivedThenUnarchivedSessionIsStartedAgainAfterAnUnsavedClose(t *testing.T) {
	path, st := keptSessionState(t)
	unwritableStateDir(t, path)
	var starts []string
	h := closeTestHub(t, st, unsavedRemoval(st), &starts)
	if _, err := h.Close(t.Context(), "kept", false); !errors.Is(err, manager.ErrSessionCloseUnsaved) {
		t.Fatalf("Close = %v, want ErrSessionCloseUnsaved", err)
	}
	restoreStateDir(t, path)
	if err := st.SetArchived("kept", true); err != nil {
		t.Fatal(err)
	}
	if err := st.SetArchived("kept", false); err != nil {
		t.Fatal(err)
	}

	h.reconcile(t.Context())

	if len(starts) != 1 || starts[0] != "kept" {
		t.Fatalf("starts = %v, want the session started again after its archive", starts)
	}
}

func TestARenamedBackSessionIsStartedAgainAfterAnUnsavedClose(t *testing.T) {
	path, st := keptSessionState(t)
	unwritableStateDir(t, path)
	var starts []string
	h := closeTestHub(t, st, unsavedRemoval(st), &starts)
	if _, err := h.Close(t.Context(), "kept", false); !errors.Is(err, manager.ErrSessionCloseUnsaved) {
		t.Fatalf("Close = %v, want ErrSessionCloseUnsaved", err)
	}
	restoreStateDir(t, path)
	if err := st.RenameSession("kept", "moved"); err != nil {
		t.Fatal(err)
	}
	if err := st.RenameSession("moved", "kept"); err != nil {
		t.Fatal(err)
	}

	h.reconcile(t.Context())

	if len(starts) != 1 || starts[0] != "kept" {
		t.Fatalf("starts = %v, want the session started again after its rename", starts)
	}
}

func TestACloseMarkOfAnOldIncarnationIsDropped(t *testing.T) {
	var marks closeMarks
	marks.begin("kept", "old")
	marks.finish("kept", true)

	if _, ok := marks.of(state.Session{Name: "kept", Incarnation: "new"}); ok {
		t.Fatal("a mark of another incarnation still blocks the session")
	}
	if _, ok := marks.of(state.Session{Name: "kept", Incarnation: "old"}); ok {
		t.Fatal("the stale mark was kept")
	}
}

func TestResumeAndRestartRefuseASessionWhoseCloseIsStillRunning(t *testing.T) {
	_, st := keptSessionState(t)
	var starts []string
	h := closeTestHub(t, st, unsavedRemoval(st), &starts)
	settle := h.BeginClose("kept")

	if err := h.Resume("kept"); !errors.Is(err, errSessionCloseInProgress) {
		t.Fatalf("Resume = %v, want errSessionCloseInProgress", err)
	}
	if err := h.RestartWithResume("kept", "token"); !errors.Is(err, errSessionCloseInProgress) {
		t.Fatalf("RestartWithResume = %v, want errSessionCloseInProgress", err)
	}
	if len(starts) != 0 || h.isLive("kept") {
		t.Fatalf("a reprise started %v while its close was running", starts)
	}
	settle(nil)
}
