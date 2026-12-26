package sessiondiff

import (
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestDefaultBranchesIgnoresAStaleOriginHeadButKeepsTheDefaults(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	gitenvtest.Git(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/gone")

	names, stale, err := DefaultBranches(t.Context(), repo, "origin/develop")
	if err != nil {
		t.Fatalf("DefaultBranches = %v, want no error", err)
	}
	if !stale {
		t.Fatal("stale = false, want true so the push can warn")
	}
	for _, want := range []string{"main", "master", "develop"} {
		if !slices.Contains(names, want) {
			t.Errorf("DefaultBranches = %v, want %s protected", names, want)
		}
	}
	if slices.Contains(names, "gone") {
		t.Errorf("DefaultBranches = %v, want the stale name ignored", names)
	}
}

func TestDefaultBranchesPropagatesAGitFailure(t *testing.T) {
	_, _, err := DefaultBranches(t.Context(), t.TempDir(), "")
	if !errors.Is(err, ErrGit) {
		t.Fatalf("DefaultBranches outside a repository = %v, want ErrGit", err)
	}
}

func TestDefaultBranchesKeepsTheNameOfAValidOriginHead(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	gitenvtest.Git(t, repo, "update-ref", "refs/remotes/origin/trunk", "main")
	gitenvtest.Git(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/trunk")

	names, _, err := DefaultBranches(t.Context(), repo, "")
	if err != nil || !slices.Contains(names, "trunk") {
		t.Fatalf("DefaultBranches = %v, %v, want trunk protected", names, err)
	}
}
