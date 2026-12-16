package worktree

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiskUsageSumsFilesAndStopsAtTheEntryCap(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a", "b", "c"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("12345"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	full, err := DiskUsage(root, DefaultUsageEntries)
	if err != nil {
		t.Fatal(err)
	}
	if full.Bytes != 15 || !full.Complete {
		t.Fatalf("full = %+v", full)
	}
	capped, err := DiskUsage(root, 2)
	if err != nil {
		t.Fatal(err)
	}
	if capped.Complete {
		t.Fatalf("capped walk reports a complete size: %+v", capped)
	}
}
