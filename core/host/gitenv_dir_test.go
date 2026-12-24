package host

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
)

func TestOriginAndPrGitReadTheTargetRepoDespiteInheritedGitDir(t *testing.T) {
	target := gitenvtest.NewRepo(t, "main")
	gitenvtest.Git(t, target, "remote", "add", "origin", "https://example.invalid/target.git")
	other := gitenvtest.NewRepo(t, "other")
	gitenvtest.Git(t, other, "remote", "add", "origin", "https://example.invalid/other.git")
	gitenvtest.PointInheritedGitDirAt(t, other)
	ctx := context.Background()

	origin, err := originOf(ctx, target)
	if err != nil || origin != "https://example.invalid/target.git" {
		t.Errorf("originOf = %q, %v; want the target origin", origin, err)
	}
	gitDir, err := checkout.Git(ctx, target, nil, "rev-parse", "--absolute-git-dir")
	if err != nil || gitDir != filepath.Join(target, ".git") {
		t.Errorf("prGit git dir = %q, %v; want %q", gitDir, err, filepath.Join(target, ".git"))
	}
}
