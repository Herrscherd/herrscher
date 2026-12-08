package service

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestSourceVersionReadsTheSourceRepoDespiteInheritedGitDir(t *testing.T) {
	src := gitenvtest.NewRepo(t, "source")
	want := gitenvtest.Git(t, src, "rev-parse", "--short", "HEAD")
	gitenvtest.PointInheritedGitDirAt(t, gitenvtest.NewRepo(t, "other"))

	if got := SourceVersion(context.Background(), src); got != want {
		t.Fatalf("SourceVersion = %q, want %q", got, want)
	}
}
