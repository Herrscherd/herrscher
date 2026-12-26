package worktree

import (
	"os"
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

func newRetireShop(t *testing.T) *workshop {
	t.Helper()
	shop := newProjectWorkshop(t)
	shop.withOrigin(t)
	return shop
}

func retireIn(t *testing.T, shop *workshop, path, branch string) error {
	t.Helper()
	return shop.inventory().RetireMerged(t.Context(), Target{Project: "work"}, path, branch)
}

func TestRetireMergedDeletesAMergedWorktreeAndItsBranch(t *testing.T) {
	shop := newRetireShop(t)
	path := shop.addFreeWorktree(t, "done")
	shop.pushBranch(t, sessionBranchOf("done"))

	if err := retireIn(t, shop, path, sessionBranchOf("done")); err != nil {
		t.Fatal(err)
	}
	requireLost(t, path)
	if hasBranch(t, shop.repo, sessionBranchOf("done")) {
		t.Fatal("the merged branch was kept")
	}
}

func TestRetireMergedKeepsEverythingWhenTheTreeIsDirty(t *testing.T) {
	shop := newRetireShop(t)
	path := shop.addFreeWorktree(t, "dirty")
	shop.pushBranch(t, sessionBranchOf("dirty"))
	if err := os.WriteFile(filepath.Join(path, "scratch.txt"), []byte("draft\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := retireIn(t, shop, path, sessionBranchOf("dirty")); err == nil {
		t.Fatal("a dirty worktree was deleted")
	}
	requireKept(t, path)
	if !hasBranch(t, shop.repo, sessionBranchOf("dirty")) {
		t.Fatal("the branch of a dirty worktree was deleted")
	}
}

func TestRetireMergedKeepsABranchWithCommitsOnlyOnThisMachine(t *testing.T) {
	shop := newRetireShop(t)
	path := shop.addFreeWorktree(t, "local")
	shop.pushBranch(t, sessionBranchOf("local"))
	commitEmpty(t, path, "not pushed")

	requireRefusal(t, retireIn(t, shop, path, sessionBranchOf("local")), RefusedNotMerged, sessionBranchOf("local"))
	requireKept(t, path)
	if !hasBranch(t, shop.repo, sessionBranchOf("local")) {
		t.Fatal("the branch with unpushed commits was deleted")
	}
}

func TestRetireMergedKeepsAnUnmergedBranch(t *testing.T) {
	shop := newRetireShop(t)
	path := shop.addFreeWorktree(t, "open")
	commitEmpty(t, path, "in review")
	shop.pushBranch(t, sessionBranchOf("open"))

	requireRefusal(t, retireIn(t, shop, path, sessionBranchOf("open")), RefusedNotMerged, sessionBranchOf("open"))
	requireKept(t, path)
}

func TestRetireMergedKeepsAWorktreeASessionStillHolds(t *testing.T) {
	shop := newRetireShop(t)
	path := shop.addOccupiedWorktree(t, "busy")
	shop.pushBranch(t, sessionBranchOf("busy"))

	requireRefusal(t, retireIn(t, shop, path, sessionBranchOf("busy")), RefusedOccupied, "busy")
	requireKept(t, path)
	if !hasBranch(t, shop.repo, sessionBranchOf("busy")) {
		t.Fatal("the branch of a held worktree was deleted")
	}
}

func TestRetireMergedRefusesABranchThePathDoesNotCheckOut(t *testing.T) {
	shop := newRetireShop(t)
	path := shop.addFreeWorktree(t, "here")
	shop.pushBranch(t, sessionBranchOf("here"))
	gitenvtest.Git(t, shop.repo, "branch", "elsewhere", "main")
	shop.pushBranch(t, "elsewhere")

	requireRefusal(t, retireIn(t, shop, path, "elsewhere"), RefusedCheckedOut, "elsewhere")
	requireKept(t, path)
	if !hasBranch(t, shop.repo, "elsewhere") {
		t.Fatal("the other branch was deleted")
	}
}

func TestRetireMergedNeverDeletesTheDefaultBranch(t *testing.T) {
	shop := newRetireShop(t)
	path := shop.addFreeWorktree(t, "guard")

	requireRefusal(t, retireIn(t, shop, path, "main"), RefusedForbidden, "main")
	requireKept(t, path)
	if !hasBranch(t, shop.repo, "main") {
		t.Fatal("the default branch was deleted")
	}
}
