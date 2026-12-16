package sessiondiff

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeleteBranchRemovesABranchStillAtTheCommitItWasChecked(t *testing.T) {
	dir := newRepo(t)
	runGit(t, dir, "branch", "feat")
	branch, found, err := BranchDistance(t.Context(), dir, "main", "feat")
	if err != nil || !found {
		t.Fatalf("BranchDistance found = %v, err = %v", found, err)
	}

	if err := DeleteBranch(t.Context(), dir, "feat", branch.Commit); err != nil {
		t.Fatal(err)
	}
	if out := runGit(t, dir, "branch", "--list", "feat"); strings.TrimSpace(out) != "" {
		t.Fatalf("feat still exists: %q", out)
	}
}

func TestDeleteBranchKeepsABranchMovedSinceItWasChecked(t *testing.T) {
	dir := newRepo(t)
	runGit(t, dir, "branch", "feat")
	checked, _, err := BranchDistance(t.Context(), dir, "main", "feat")
	if err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "checkout", "-q", "feat")
	writeFile(t, filepath.Join(dir, "b.txt"), "x\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "moved")
	moved := strings.TrimSpace(runGit(t, dir, "rev-parse", "refs/heads/feat"))

	err = DeleteBranch(t.Context(), dir, "feat", checked.Commit)
	if !errors.Is(err, ErrBranchMoved) {
		t.Fatalf("err = %v, want ErrBranchMoved", err)
	}
	if got := strings.TrimSpace(runGit(t, dir, "rev-parse", "refs/heads/feat")); got != moved {
		t.Fatalf("feat points to %s, want the moved commit %s", got, moved)
	}
}
