package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheStateFileAndItsDirectoryAreOwnerOnly(t *testing.T) {
	root := t.TempDir()

	statePath := filepath.Join(root, "state", "state.json")
	must(t, NewState(statePath).Save())
	assertMode(t, statePath, 0o600)
	assertMode(t, filepath.Dir(statePath), 0o750)
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("%s mode = %o, want %o", path, got, want)
	}
}
