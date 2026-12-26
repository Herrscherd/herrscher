package worktree

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func (w *workshop) withOrigin(t *testing.T) {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "origin.git")
	gitenvtest.Git(t, filepath.Dir(bare), "init", "-q", "--bare", "-b", "main", bare)
	gitenvtest.Git(t, w.repo, "remote", "add", "origin", bare)
	gitenvtest.Git(t, w.repo, "push", "-q", "origin", "main")
	gitenvtest.Git(t, w.repo, "remote", "set-head", "origin", "main")
}

func (w *workshop) pushBranch(t *testing.T, name string) {
	t.Helper()
	gitenvtest.Git(t, w.repo, "push", "-q", "origin", name)
}

func newOriginWorkshop(t *testing.T) *workshop {
	t.Helper()
	shop := newProjectWorkshop(t)
	shop.withOrigin(t)
	return shop
}
