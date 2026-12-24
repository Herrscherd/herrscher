package host

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestTheSelfToolsEntryFollowsItsSessionThroughARename(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Worktree: "/wt/s1"}, nil); err != nil {
		t.Fatal(err)
	}
	drift := bindSelfToolsDrift(store)
	drift.record("s1", []string{".mcp.json"})
	if err := store.RenameSession("s1", "s2"); err != nil {
		t.Fatal(err)
	}
	if missing := drift.missing(); len(missing) != 1 || missing[0] != "s2: .mcp.json" {
		t.Fatalf("missing herrscher entries after renaming s1 to s2 = %q, want s2: .mcp.json alone", missing)
	}
	if _, err := store.RemoveSession("s2"); err != nil {
		t.Fatal(err)
	}
	if missing := drift.missing(); len(missing) != 0 {
		t.Fatalf("missing herrscher entries after deleting the renamed session = %q, want none", missing)
	}
}

func TestTheSelfToolsEntryStaysWhenItsRemovalIsNotSaved(t *testing.T) {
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
	if _, err := store.RemoveSession("s1"); !errors.Is(err, errSave) {
		t.Fatalf("RemoveSession with a refused save = %v, want the save error", err)
	}
	if _, stillThere := store.FindSession("s1"); !stillThere {
		t.Fatal("the session left memory although its removal was not saved")
	}
	if missing := drift.missing(); len(missing) != 1 || missing[0] != "s1: .mcp.json" {
		t.Fatalf("missing herrscher entries after a removal whose save failed = %q, want s1: .mcp.json alone", missing)
	}
}
