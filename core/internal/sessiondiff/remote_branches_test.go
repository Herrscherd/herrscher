package sessiondiff

import (
	"path/filepath"
	"testing"
)

func TestRemoteBranchesListsRemoteTrackingBranchesAgainstTheBaseWithoutTheSymbolicHead(t *testing.T) {
	source := newRepo(t)
	writeFile(t, filepath.Join(source, "b.txt"), "two\n")
	runGit(t, source, "add", "-A")
	runGit(t, source, "commit", "-q", "-m", "ahead")
	bare := filepath.Join(t.TempDir(), "origin.git")
	runGit(t, t.TempDir(), "init", "-q", "--bare", bare)
	runGit(t, bare, "symbolic-ref", "HEAD", "refs/heads/main")
	runGit(t, source, "push", "-q", bare, "main", "session/x")
	clone := filepath.Join(t.TempDir(), "clone")
	runGit(t, t.TempDir(), "clone", "-q", bare, clone)

	branches, truncated, err := RemoteBranches(t.Context(), clone, "origin/main")
	if err != nil {
		t.Fatal(err)
	}
	if truncated {
		t.Fatal("two branches are reported as truncated")
	}
	byName := make(map[string]LocalBranch, len(branches))
	for _, branch := range branches {
		byName[branch.Name] = branch
	}
	if len(byName) != 2 || byName["origin/HEAD"].Name != "" {
		t.Fatalf("remote branches = %+v, want origin/main and origin/session/x without origin/HEAD", branches)
	}
	if main := byName["origin/main"]; !main.IsMerged() {
		t.Fatalf("origin/main = %+v, want merged into main", main)
	}
	if work := byName["origin/session/x"]; work.IsMerged() || work.Ahead != 1 {
		t.Fatalf("origin/session/x = %+v, want one commit ahead of main and not merged", work)
	}
}
