package host

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func unsavedRemoval(st *state.State) func(string) error {
	return func(name string) error {
		_, removeErr := st.RemoveSession(name)
		return fmt.Errorf("%w: %w", lifecycle.ErrCloseUnsaved, removeErr)
	}
}

func TestACloseFromTheCommandLineKeepsTheBridgeDownThroughReconcile(t *testing.T) {
	path, st := keptSessionState(t)
	unwritableStateDir(t, path)
	var starts []string
	h := closeTestHub(t, st, unsavedRemoval(st), &starts)

	if _, err := h.dispatchAuthorized(t.Context(), []string{nsSession, "close", "--name", "kept"}); !errors.Is(err, lifecycle.ErrCloseUnsaved) {
		t.Fatalf("dispatchAuthorized = %v, want ErrSessionCloseUnsaved", err)
	}
	h.presence.Reconcile(t.Context())

	if len(starts) != 0 {
		t.Fatalf("the bridge of %v was started although its close was not saved", starts)
	}
}
