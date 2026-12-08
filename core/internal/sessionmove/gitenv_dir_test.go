package sessionmove

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestGitTextReadsTheTargetRepoDespiteInheritedGitDir(t *testing.T) {
	target := gitenvtest.NewRepo(t, "main")
	gitenvtest.PointInheritedGitDirAt(t, gitenvtest.NewRepo(t, "other"))
	got, err := gitText(context.Background(), target, nil, "rev-parse", "--absolute-git-dir")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(target, ".git"); got != want {
		t.Fatalf("git dir = %q, want %q", got, want)
	}
}
