package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadStateWithoutSessionTitleLoadsAnEmptyTitle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(`{"sessions":[{"name":"alpha","agent":"roblox"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	sess, ok := st.FindSession("alpha")
	if !ok {
		t.Fatal("session alpha not loaded")
	}
	if sess.Title != "" {
		t.Fatalf("Title = %q, want empty for a state written before titles", sess.Title)
	}
}
