package gitenv_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestASymbolicGitDirWhoseWorktreeLeavesTheWorktreeIsRefused(t *testing.T) {
	isolateGitConfig(t)
	elsewhere := gitenvtest.NewRepo(t, "main")
	gitenvtest.Git(t, elsewhere, "config", "core.worktree", "../")
	work := t.TempDir()
	if err := os.Symlink(filepath.Join(elsewhere, ".git"), filepath.Join(work, ".git")); err != nil {
		t.Fatal(err)
	}

	err := gitenv.CommandIn(t.Context(), work, "status", "--porcelain").Run()
	if _, refused := errors.AsType[gitenv.WorktreeRedirectError](err); !refused {
		t.Fatalf("err = %v, want WorktreeRedirectError for a .git symlink whose core.worktree leaves the worktree", err)
	}
}
