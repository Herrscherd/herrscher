package scope

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestRepoLookupsReadTheTargetRepoDespiteInheritedGitDir(t *testing.T) {
	target := gitenvtest.NewRepo(t, "main")
	gitenvtest.PointInheritedGitDirAt(t, gitenvtest.NewRepo(t, "other"))
	ctx := context.Background()

	if got := RepoRoot(ctx, target); got != target {
		t.Errorf("RepoRoot = %q, want %q", got, target)
	}
	if got, want := ProjectFromDir(ctx, target), nameOf(filepath.Base(target)); got != want {
		t.Errorf("ProjectFromDir = %q, want %q", got, want)
	}
}
