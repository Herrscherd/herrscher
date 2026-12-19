package sessiondiff

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestoreBranchNeverOverwritesABranchThatExists(t *testing.T) {
	dir := newRepo(t)
	base := strings.TrimSpace(runGit(t, dir, "rev-parse", "main"))
	runGit(t, dir, "checkout", "-q", "-b", "kept")
	writeFile(t, filepath.Join(dir, "c.txt"), "c\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "made meanwhile")
	kept := strings.TrimSpace(runGit(t, dir, "rev-parse", "refs/heads/kept"))

	if err := RestoreBranch(t.Context(), dir, "kept", base); !errors.Is(err, ErrBranchExists) {
		t.Fatalf("restore over an existing branch answered %v, want ErrBranchExists", err)
	}
	if got := strings.TrimSpace(runGit(t, dir, "rev-parse", "refs/heads/kept")); got != kept {
		t.Fatalf("refs/heads/kept = %s after a refused restore, want %s: the commit made meanwhile is lost", got, kept)
	}
	if err := RestoreBranch(t.Context(), dir, "gone", base); err != nil {
		t.Fatalf("restore of a missing branch: %v", err)
	}
	if got := strings.TrimSpace(runGit(t, dir, "rev-parse", "refs/heads/gone")); got != base {
		t.Fatalf("refs/heads/gone = %s, want the restored commit %s", got, base)
	}
}

func TestRestoreBranchReportsABranchItCannotCreateWithoutOverwritingAnything(t *testing.T) {
	dir := newRepo(t)
	base := strings.TrimSpace(runGit(t, dir, "rev-parse", "main"))
	lock := filepath.Join(dir, ".git", "refs", "heads", "gone.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBranch(t.Context(), dir, "gone", base); !errors.Is(err, ErrBranchNotRestored) {
		t.Fatalf("restore under a held lock answered %v, want ErrBranchNotRestored", err)
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBranch(t.Context(), dir, "gone", base); err != nil {
		t.Fatalf("restore once the lock is released: %v", err)
	}
}
