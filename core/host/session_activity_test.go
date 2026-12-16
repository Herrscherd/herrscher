package host

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestBranchCommitsAheadCountsOnlyTheBranchBeyondItsBase(t *testing.T) {
	dir := t.TempDir()
	gitIn(t.Context(), t, dir, "init", "-q", "-b", "main")
	gitIn(t.Context(), t, dir, "commit", "-q", "--allow-empty", "-m", "base")
	gitIn(t.Context(), t, dir, "checkout", "-q", "-b", "feat")
	for range 3 {
		gitIn(t.Context(), t, dir, "commit", "-q", "--allow-empty", "-m", "work")
	}
	got, err := branchCommitsAhead(t.Context(), dir, "main", gitLogLimit)
	if err != nil || got != 3 {
		t.Fatalf("branchCommitsAhead = %d, %v; want 3", got, err)
	}
	capped, err := branchCommitsAhead(t.Context(), dir, "main", 2)
	if err != nil || capped != 2 {
		t.Fatalf("branchCommitsAhead capped at 2 = %d, %v; want 2", capped, err)
	}
}

func TestBranchCommitsUnknownWithoutBranchOrOnAHost(t *testing.T) {
	if got := branchCommits(t.Context(), state.Session{Name: "lead"}, "", newRepoBases()); got != nil {
		t.Fatalf("no branch: branchCommits = %d, want unknown", *got)
	}
	if got := branchCommits(t.Context(), state.Session{Name: "lead", Host: "vps"}, "feat", newRepoBases()); got != nil {
		t.Fatalf("remote host: branchCommits = %d, want unknown", *got)
	}
}

func TestBranchCommitsUnknownOnAHostWhoseDirIsALocalRepo(t *testing.T) {
	dir := t.TempDir()
	gitIn(t.Context(), t, dir, "init", "-q", "-b", "main")
	gitIn(t.Context(), t, dir, "commit", "-q", "--allow-empty", "-m", "base")
	gitIn(t.Context(), t, dir, "checkout", "-q", "-b", "feat")
	gitIn(t.Context(), t, dir, "commit", "-q", "--allow-empty", "-m", "work")
	sess := state.Session{Name: "lead", Host: "vps", Dir: dir}
	if got := branchCommits(t.Context(), sess, "feat", newRepoBases()); got != nil {
		t.Fatalf("remote host with a local repo: branchCommits = %d, want unknown", *got)
	}
}

func TestRepoBasesResolveOnceForSessionsSharingARepository(t *testing.T) {
	ctx := t.Context()
	repo := t.TempDir()
	gitIn(ctx, t, repo, "init", "-q", "-b", "main")
	gitIn(ctx, t, repo, "commit", "-q", "--allow-empty", "-m", "base")
	worktree := filepath.Join(t.TempDir(), "wt")
	gitIn(ctx, t, repo, "worktree", "add", "-q", "-b", "other", worktree)
	bases := newRepoBases()
	for _, dir := range []string{repo, worktree} {
		base, err := bases.sessionBase(ctx, dir, state.Session{Name: "lead", Dir: dir})
		if err != nil || base != "main" {
			t.Fatalf("sessionBase(%s) = %q, %v; want main", dir, base, err)
		}
	}
	if len(bases.resolved) != 1 {
		t.Fatalf("resolved %d repositories, want 1: %+v", len(bases.resolved), bases.resolved)
	}
}

func TestMessageCountCountsOnlyUserAndAssistantMessages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lead.jsonl")
	lines := "{\"ts\":\"2026-12-16T09:00:00Z\",\"role\":\"user\",\"text\":\"salut\"}\n" +
		"{\"ts\":\"2026-12-16T09:00:05Z\",\"role\":\"assistant\",\"text\":\"bonjour\"}\n" +
		"{\"ts\":\"2026-12-16T09:00:06Z\",\"role\":\"assistant\",\"text\":\"\"}\n" +
		"{\"ts\":\"2026-12-16T09:00:07Z\",\"role\":\"notice\",\"text\":\"avis\"}\n" +
		"{\"ts\":\"2026-12-16T09:00:08Z\",\"role\":\"system\",\"text\":\"consigne\"}\n"
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	got := messageCount(t.Context(), transcripts.NewCache(discardLogger()), path)
	if got == nil || *got != 2 {
		t.Fatalf("messageCount = %v, want 2 (the tool-only turn and the notice and system entries are not messages)", got)
	}
}

func TestMessageCountUnknownWithoutTranscript(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent.jsonl")
	if got := messageCount(t.Context(), transcripts.NewCache(discardLogger()), missing); got != nil {
		t.Fatalf("messageCount = %d, want unknown", *got)
	}
}

func TestMessageCountUnknownOnceTheBudgetIsSpent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lead.jsonl")
	line := "{\"ts\":\"2026-12-16T09:00:00Z\",\"role\":\"user\",\"text\":\"salut\"}\n"
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := messageCount(ctx, transcripts.NewCache(discardLogger()), path); got != nil {
		t.Fatalf("messageCount with the budget spent = %d, want unknown", *got)
	}
}
