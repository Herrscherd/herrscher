package host

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestARenameWhoseSaveFailsKeepsTheSessionRenamedAndItsEntry(t *testing.T) {
	saving := true
	errSave := errors.New("save refused")
	store := state.NewStateWith(filepath.Join(t.TempDir(), "state.json"), func(name string, data []byte, perm os.FileMode) error {
		if !saving {
			return errSave
		}
		return os.WriteFile(name, data, perm)
	})
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Worktree: "/wt/s1"}, nil); err != nil {
		t.Fatal(err)
	}
	drift := bindSelfToolsDrift(store)
	drift.record("s1", []string{".mcp.json"})
	saving = false
	if err := store.RenameSession("s1", "s2"); !errors.Is(err, errSave) {
		t.Fatalf("RenameSession with a refused save = %v, want the save error", err)
	}
	if _, found := store.FindSession("s2"); !found {
		t.Fatal("the session is not renamed in memory after a refused save")
	}
	if _, found := store.FindSession("s1"); found {
		t.Fatal("the old name is still in memory after a refused save")
	}
	if missing := drift.missing(); len(missing) != 1 || missing[0] != "s2: .mcp.json" {
		t.Fatalf("missing herrscher entries after a rename whose save failed = %q, want s2: .mcp.json", missing)
	}
}
