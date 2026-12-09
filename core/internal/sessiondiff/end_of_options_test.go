package sessiondiff

import "testing"

func TestMergeBaseWithAcceptsABaseThatLooksLikeAFlag(t *testing.T) {
	dir := newRepo(t)
	runGit(t, dir, "update-ref", "refs/heads/-sevil", "HEAD")
	head := runGitTrimmed(t, dir, "rev-parse", "HEAD")

	got, err := mergeBaseWith(t.Context(), dir, "-sevil")
	if err != nil {
		t.Fatal(err)
	}
	if got != head {
		t.Fatalf("merge base = %q, want %q", got, head)
	}
}

func TestMergedAcceptsABaseThatLooksLikeAFlag(t *testing.T) {
	dir := newRepo(t)
	runGit(t, dir, "update-ref", "refs/heads/-sevil", "HEAD")

	reachable, err := Merged(t.Context(), dir, "-sevil")
	if err != nil {
		t.Fatal(err)
	}
	if !reachable {
		t.Fatal("HEAD is reachable from -sevil, Merged reported false")
	}
}
