package worktree

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestRepoQueriesReadTheTargetRepoDespiteInheritedGitDir(t *testing.T) {
	target := gitenvtest.NewRepo(t, "feature")
	if err := os.WriteFile(filepath.Join(target, "dirty.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitenvtest.PointInheritedGitDirAt(t, gitenvtest.NewRepo(t, "main"))
	ctx := context.Background()
	w := NewWorktreer(clitext.NewMessages(), "inst")

	branch, err := w.BranchAt(ctx, target)
	if err != nil || branch != "feature" {
		t.Errorf("BranchAt = %q, %v; want feature", branch, err)
	}
	clean, err := w.IsCleanAt(ctx, target)
	if err != nil || clean {
		t.Errorf("IsCleanAt = %v, %v; want false (dirty.txt is untracked)", clean, err)
	}
	exists, err := w.BranchExistsAt(ctx, target, "feature")
	if err != nil || !exists {
		t.Errorf("BranchExistsAt(feature) = %v, %v; want true", exists, err)
	}
	outside, err := OutsideAnyRepository(ctx, t.TempDir())
	if err != nil || !outside {
		t.Errorf("OutsideAnyRepository(plain dir) = %v, %v; want true", outside, err)
	}
}
