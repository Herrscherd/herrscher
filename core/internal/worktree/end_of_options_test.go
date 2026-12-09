package worktree

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

func TestMergeCommandNeverRunsTheStrategyNamedByABranchThatLooksLikeAFlag(t *testing.T) {
	repo := initRepo(t)
	commitFile(t, repo, "f.txt", "base\n", "base file")
	current := currentBranch(t, repo)
	gitAt(t, repo, "checkout", "-q", "-b", "side")
	commitFile(t, repo, "side.txt", "side\n", "side work")
	gitAt(t, repo, "checkout", "-q", current)
	commitFile(t, repo, "main.txt", "main\n", "main work")
	gitAt(t, repo, "update-ref", "refs/heads/-sevil", "side")

	marker := filepath.Join(t.TempDir(), "fired")
	shims := t.TempDir()
	writeStrategyShim(t, filepath.Join(shims, "git-merge-evil"), marker)
	t.Setenv("PATH", shims+string(os.PathListSeparator)+os.Getenv("PATH"))

	if out, err := exec.CommandContext(t.Context(), "git", mergeArgs(repo, "-sevil")...).CombinedOutput(); err != nil {
		t.Fatalf("merge of -sevil: %v\n%s", err, out)
	}
	if fired(marker) {
		t.Fatal("mergeArgs ran git-merge-evil for a branch named -sevil")
	}
}

func TestWorktreeCommandsAcceptAPathThatLooksLikeAFlag(t *testing.T) {
	repo := initRepo(t)
	t.Chdir(repo)
	gitAt(t, repo, "update-ref", "refs/heads/attached", "HEAD")

	runWorktreeArgs(t, subWorktreeArgs(repo, createWorktreeArgs("-created", "created", "")))
	if _, err := os.Stat("-created"); err != nil {
		t.Fatalf("worktree add did not create -created: %v", err)
	}
	runWorktreeArgs(t, subWorktreeArgs(repo, attachWorktreeArgs("-attached", "attached")))
	if _, err := os.Stat("-attached"); err != nil {
		t.Fatalf("worktree add did not attach -attached: %v", err)
	}
	runWorktreeArgs(t, subWorktreeArgs(repo, removeWorktreeArgs("-created", false)))
	if _, err := os.Stat("-created"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("worktree remove left -created behind: %v", err)
	}
}

func runWorktreeArgs(t *testing.T, args []string) {
	t.Helper()
	if out, err := gitenv.Command(t.Context(), args...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
