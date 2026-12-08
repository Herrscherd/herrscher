package checkpoint

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestGitReadsTheTargetRepoDespiteInheritedGitDir(t *testing.T) {
	target := gitenvtest.NewRepo(t, "main")
	gitenvtest.PointInheritedGitDirAt(t, gitenvtest.NewRepo(t, "other"))
	out, err := git(context.Background(), target, nil, nil, "rev-parse", "--absolute-git-dir")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(string(out)), filepath.Join(target, ".git"); got != want {
		t.Fatalf("git dir = %q, want %q", got, want)
	}
}
