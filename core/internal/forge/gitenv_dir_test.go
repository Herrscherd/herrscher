package forge

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestExecRunnerGitReadsTheRunDirRepoDespiteInheritedGitDir(t *testing.T) {
	target := gitenvtest.NewRepo(t, "main")
	gitenvtest.PointInheritedGitDirAt(t, gitenvtest.NewRepo(t, "other"))
	out, err := execRunner{}.run(context.Background(), target, nil, "git", "rev-parse", "--absolute-git-dir")
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got, want := strings.TrimSpace(string(out)), filepath.Join(target, ".git"); got != want {
		t.Fatalf("git dir = %q, want %q", got, want)
	}
}
