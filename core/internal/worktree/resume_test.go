package worktree

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestResumeTakesOverAFreeWorktreeOfTheInstance(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")
	path, err := w.Create(context.Background(), repo, "ch-1", "")
	if err != nil {
		t.Fatal(err)
	}
	checkout, err := w.Resume(context.Background(), repo, path)
	if err != nil {
		t.Fatalf("Resume = %v, want the free worktree taken over", err)
	}
	if checkout.Path != path {
		t.Fatalf("Resume path = %q, want %q", checkout.Path, path)
	}
}

func TestResumeRefusesAPathThatIsNotAWorktreeOfTheInstance(t *testing.T) {
	repo := initRepo(t)
	w := NewWorktreer(clitext.NewMessages(), "inst")
	outside := t.TempDir()
	missing, err := w.Create(context.Background(), repo, "ch-gone", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(missing); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{outside, missing} {
		_, err := w.Resume(context.Background(), repo, path)
		refusal, ok := errors.AsType[*RefusedError](err)
		if !ok || refusal.Refusal != RefusedWorktreePath {
			t.Fatalf("Resume(%q) = %v, want the path refused as not a worktree", path, err)
		}
	}
}
