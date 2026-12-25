package gitenv_test

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestOriginReadsTheRepositoryItNamesDespiteInheritedGitDir(t *testing.T) {
	const origin = "https://example.invalid/target.git"
	target := gitenvtest.NewRepo(t, "main")
	gitenvtest.Git(t, target, "remote", "add", "origin", origin)
	other := gitenvtest.NewRepo(t, "other")
	gitenvtest.Git(t, other, "remote", "add", "origin", "https://example.invalid/other.git")
	gitenvtest.PointInheritedGitDirAt(t, other)
	if got, err := gitenv.Origin(t.Context(), target); err != nil || got != origin {
		t.Fatalf("Origin = %q, %v, want %q", got, err, origin)
	}
}

func TestOriginReportsADirectoryItCannotRead(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	for name, dir := range map[string]string{
		"a repository without an origin": gitenvtest.NewRepo(t, "main"),
		"not a repository":               t.TempDir(),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := gitenv.Origin(t.Context(), dir)
			if refusal, ok := errors.AsType[*gitenv.OriginReadError](err); !ok || refusal.Dir != dir {
				t.Fatalf("Origin = %v, want an OriginReadError for %s", err, dir)
			}
		})
	}
}
