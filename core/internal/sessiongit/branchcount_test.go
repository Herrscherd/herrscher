package sessiongit

import (
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func quietCounter() *BranchCounter {
	return NewBranchCounter(slog.New(slog.DiscardHandler))
}

func branchAhead(t *testing.T, commits int) string {
	t.Helper()
	dir := gitenvtest.NewRepo(t, "main")
	gitenvtest.Git(t, dir, "checkout", "-q", "-b", "feat")
	for range commits {
		gitenvtest.Git(t, dir, "commit", "-q", "--allow-empty", "-m", "work")
	}
	return dir
}

func TestBranchCommitsCountOnlyTheBranchBeyondItsBase(t *testing.T) {
	got := quietCounter().Commits(t.Context(), Session{Name: "lead", Dir: branchAhead(t, 3)}, "feat")
	if got == nil || *got != 3 {
		t.Fatalf("Commits = %v, want 3", got)
	}
}

func TestBranchCommitsStopAtTheMostAStatusLists(t *testing.T) {
	got := quietCounter().Commits(t.Context(), Session{Name: "lead", Dir: branchAhead(t, logLimit+1)}, "feat")
	if got == nil || *got != logLimit {
		t.Fatalf("Commits = %v, want the cap %d", got, logLimit)
	}
}

func TestBranchCommitsUnknownWithoutBranchOrOnAHost(t *testing.T) {
	if got := quietCounter().Commits(t.Context(), Session{Name: "lead"}, ""); got != nil {
		t.Fatalf("no branch: Commits = %d, want unknown", *got)
	}
	if got := quietCounter().Commits(t.Context(), Session{Name: "lead", Remote: true}, "feat"); got != nil {
		t.Fatalf("remote host: Commits = %d, want unknown", *got)
	}
}

func TestBranchCommitsUnknownOnAHostWhoseDirIsALocalRepo(t *testing.T) {
	session := Session{Name: "lead", Remote: true, Dir: branchAhead(t, 1)}
	if got := quietCounter().Commits(t.Context(), session, "feat"); got != nil {
		t.Fatalf("remote host with a local repo: Commits = %d, want unknown", *got)
	}
}

func TestTheBaseIsResolvedOnceForSessionsSharingARepository(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	worktree := filepath.Join(t.TempDir(), "wt")
	gitenvtest.Git(t, repo, "worktree", "add", "-q", "-b", "other", worktree)
	counter := quietCounter()
	for _, dir := range []string{repo, worktree} {
		base, err := counter.base(t.Context(), Session{Name: "lead", Dir: dir})
		if err != nil || base != "main" {
			t.Fatalf("base(%s) = %q, %v; want main", dir, base, err)
		}
	}
	if len(counter.bases) != 1 {
		t.Fatalf("resolved %d repositories, want 1: %+v", len(counter.bases), counter.bases)
	}
}
