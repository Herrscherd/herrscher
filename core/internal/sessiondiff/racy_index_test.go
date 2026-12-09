package sessiondiff

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDiffSeesASameSizeEditMadeInTheTickOfTheIndex(t *testing.T) {
	dir := t.TempDir()
	tick := time.Now().Add(-time.Hour).Truncate(time.Second)
	runGit(t, dir, "init", "-q", "-b", "main")
	runGit(t, dir, "config", "core.trustctime", "false")
	tracked := filepath.Join(dir, "a.txt")
	writeFile(t, tracked, "one\ntwo\n")
	stampAt(t, tracked, tick)
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "base")
	runGit(t, dir, "checkout", "-q", "-b", "session/x")
	writeFile(t, tracked, "changed\n")
	stampAt(t, tracked, tick)
	stampAt(t, filepath.Join(dir, ".git", "index"), tick)

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	edited := fileNamed(t, changes, "a.txt")
	if edited.Added != 1 || edited.Removed != 2 {
		t.Fatalf("a.txt = %+v, want 1 line added and 2 removed", edited)
	}
}

func stampAt(t *testing.T, path string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}
