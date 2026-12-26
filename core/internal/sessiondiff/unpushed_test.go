package sessiondiff

import (
	"path/filepath"
	"testing"
)

func cloneWithRemoteBranch(t *testing.T) string {
	t.Helper()
	source := newRepo(t)
	bare := filepath.Join(t.TempDir(), "origin.git")
	runGit(t, t.TempDir(), "init", "-q", "--bare", bare)
	runGit(t, source, "push", "-q", bare, "main")
	clone := filepath.Join(t.TempDir(), "clone")
	runGit(t, t.TempDir(), "clone", "-q", bare, clone)
	runGit(t, clone, "config", "user.name", "fixture")
	runGit(t, clone, "config", "user.email", "fixture@example.invalid")
	return clone
}

func TestUnpushedCountsTheCommitsAheadOfTheTrackedBranchOnly(t *testing.T) {
	clone := cloneWithRemoteBranch(t)
	runGit(t, clone, "checkout", "-q", "-b", "feat")
	runGit(t, clone, "commit", "-q", "--allow-empty", "-m", "pushed")
	runGit(t, clone, "push", "-q", "-u", "origin", "feat")
	runGit(t, clone, "commit", "-q", "--allow-empty", "-m", "local one")
	runGit(t, clone, "commit", "-q", "--allow-empty", "-m", "local two")
	runGit(t, clone, "push", "-q", "origin", "HEAD:refs/heads/elsewhere")

	unpushed, err := Unpushed(t.Context(), clone)
	if err != nil {
		t.Fatal(err)
	}
	if unpushed != 2 {
		t.Fatalf("unpushed = %d, want the two commits missing from origin/feat", unpushed)
	}
}

func TestUnpushedCountsAgainstEveryRemoteBranchWhenTheBranchTracksNone(t *testing.T) {
	clone := cloneWithRemoteBranch(t)
	runGit(t, clone, "checkout", "-q", "-b", "feat")
	runGit(t, clone, "commit", "-q", "--allow-empty", "-m", "local")

	unpushed, err := Unpushed(t.Context(), clone)
	if err != nil {
		t.Fatal(err)
	}
	if unpushed != 1 {
		t.Fatalf("unpushed = %d, want the one commit no remote branch holds", unpushed)
	}
	runGit(t, clone, "push", "-q", "origin", "HEAD:refs/heads/feat")
	unpushed, err = Unpushed(t.Context(), clone)
	if err != nil {
		t.Fatal(err)
	}
	if unpushed != 0 {
		t.Fatalf("unpushed after the push = %d, want 0", unpushed)
	}
}
