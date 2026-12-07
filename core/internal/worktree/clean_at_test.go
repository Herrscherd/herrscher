package worktree

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestIsCleanAtLeavesAStaleIndexAlone(t *testing.T) {
	repo := initRepo(t)
	commitFile(t, repo, "f.txt", "base\n", "base file")
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(repo, "f.txt"), later, later); err != nil {
		t.Fatal(err)
	}
	indexPath := filepath.Join(repo, ".git", "index")
	before, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	clean, err := NewWorktreer(clitext.NewMessages(), "inst").IsCleanAt(t.Context(), repo)
	if err != nil {
		t.Fatalf("IsCleanAt: %v", err)
	}
	if !clean {
		t.Fatal("IsCleanAt reported a touched but unchanged file as dirty")
	}
	after, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("IsCleanAt rewrote .git/index: the status read must not take the optional lock")
	}
}
