package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadStateRefusesAnyOtherFormat(t *testing.T) {
	for _, found := range []int{0, 2} {
		t.Run(fmt.Sprintf("format %d", found), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state.json")
			content := fmt.Sprintf(`{"format": %d, "instanceID": "alice", "sessions": []}`, found)
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := LoadState(path)
			refused, ok := errors.AsType[*IncompatibleFormatError](err)
			if !ok || refused.Found != found || refused.Supported != CurrentFormat || refused.Path != path {
				t.Fatalf("LoadState = %v, want an IncompatibleFormatError naming format %d and %s", err, found, path)
			}
		})
	}
}

func TestAFreshStateIsWrittenInTheCurrentFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	fresh, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = fresh.SetInstanceID("alice"); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Format != CurrentFormat {
		t.Fatalf("reloaded format = %d, want %d", reloaded.Format, CurrentFormat)
	}
}

func TestAnEmptyStateFileIsAFreshState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState of an empty file = %v, want a fresh state", err)
	}
	if loaded.Format != CurrentFormat || len(loaded.SnapshotSessions()) != 0 {
		t.Fatalf("empty file loaded as format %d with %d sessions, want a fresh state", loaded.Format, len(loaded.SnapshotSessions()))
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
