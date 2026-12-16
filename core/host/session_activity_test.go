package host

import (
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
	if got := branchCommits(t.Context(), state.Session{Name: "lead"}, ""); got != nil {
		t.Fatalf("no branch: branchCommits = %d, want unknown", *got)
	}
	if got := branchCommits(t.Context(), state.Session{Name: "lead", Host: "vps"}, "feat"); got != nil {
		t.Fatalf("remote host: branchCommits = %d, want unknown", *got)
	}
}

func TestMessageCountCountsUserAndAssistantEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lead.jsonl")
	lines := "{\"ts\":\"2026-12-16T09:00:00Z\",\"role\":\"user\",\"text\":\"salut\"}\n" +
		"{\"ts\":\"2026-12-16T09:00:05Z\",\"role\":\"assistant\",\"text\":\"bonjour\"}\n"
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	got := messageCount(transcripts.NewCache(discardLogger()), path)
	if got == nil || *got != 2 {
		t.Fatalf("messageCount = %v, want 2", got)
	}
}

func TestMessageCountUnknownWithoutTranscript(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent.jsonl")
	if got := messageCount(transcripts.NewCache(discardLogger()), missing); got != nil {
		t.Fatalf("messageCount = %d, want unknown", *got)
	}
}
