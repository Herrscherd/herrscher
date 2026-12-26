package sessioncmd

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAClosePersistFailureIsReportedAndNotRestarted(t *testing.T) {
	h, _, sup, _, _, st := newStage(t, "")
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "gone", ChannelID: "42", Type: "text", Worktree: "/wt/x"}, nil); err != nil {
		t.Fatal(err)
	}
	makeStateDirUnwritable(t, st.Path())
	sup.started = nil

	_, err := h.needs().close(context.Background(), args("name", "gone", "force", "true"))
	if !errors.Is(err, lifecycle.ErrCloseUnsaved) {
		t.Fatalf("err = %v, want lifecycle.ErrCloseUnsaved", err)
	}
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("err = %v, want the write failure kept in its chain", err)
	}
	if len(sup.started) != 0 {
		t.Fatalf("started=%v, want no bridge restarted for a session that was closed", sup.started)
	}
	if _, ok := st.FindSession("gone"); !ok {
		t.Fatal("the session must stay listed when its removal was not saved")
	}
}

func makeStateDirUnwritable(t *testing.T, statePath string) {
	t.Helper()
	dir := filepath.Dir(statePath)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Errorf("restore %s: %v", dir, err)
		}
	})
	if err := os.WriteFile(filepath.Join(dir, "probe"), nil, 0o600); err == nil {
		t.Fatal("the state directory is still writable (root?): the close cannot fail")
	}
}
