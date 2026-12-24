package worktree

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func requireLost(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%s is still there, or unreadable: %v", path, err)
	}
}

func requireKept(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("%s was removed: %v", path, err)
	}
}

func TestDeleteWorktreeRemovesAFreeWorktreeAndKeepsItsBranch(t *testing.T) {
	shop := newProjectWorkshop(t)
	path := shop.addFreeWorktree(t, "free")

	if err := shop.inventory().DeleteWorktree(t.Context(), path, false); err != nil {
		t.Fatal(err)
	}
	requireLost(t, path)
	if !hasBranch(t, shop.repo, sessionBranchOf("free")) {
		t.Fatal("the branch of the worktree was deleted with it")
	}
}

func TestDeleteWorktreeRefusesAPathItDoesNotListWhateverItPointsAt(t *testing.T) {
	shop := newProjectWorkshop(t)
	listed := shop.addFreeWorktree(t, "free")
	link := shop.sessionPath("link")
	if err := os.Symlink(listed, link); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(t.TempDir(), "foreign")
	newRepositoryAt(t, foreign, "main")
	gitenvtest.Git(t, foreign, "worktree", "add", "-q", "-b", "elsewhere", filepath.Join(t.TempDir(), "elsewhere"), "main")

	for name, given := range map[string]string{
		"relative":           "free",
		"with dot-dot":       listed + "/../free",
		"unknown":            shop.sessionPath("ghost"),
		"outside the root":   filepath.Join(foreign, ".."),
		"symbolic link":      link,
		"worktree elsewhere": filepath.Join(foreign, ".git"),
	} {
		t.Run(name, func(t *testing.T) {
			requireRefusal(t, shop.inventory().DeleteWorktree(t.Context(), given, true), RefusedWorktreePath, given)
		})
	}
	requireKept(t, listed)
	requireKept(t, foreign)
}

func TestDeleteWorktreeRefusesASymbolicLinkEvenWhenAnArchivedSessionListsIt(t *testing.T) {
	shop := newProjectWorkshop(t)
	target := shop.addFreeWorktree(t, "target")
	link := shop.sessionPath("link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	shop.occupy("old", link)
	shop.occupants[0].Archived = true

	requireRefusal(t, shop.inventory().DeleteWorktree(t.Context(), link, true), RefusedWorktreePath, link)
	requireKept(t, target)
}

func TestDeleteWorktreeRefusesAWorktreeASessionHoldsEvenWithForce(t *testing.T) {
	shop := newProjectWorkshop(t)
	path := shop.addOccupiedWorktree(t, "busy")

	requireRefusal(t, shop.inventory().DeleteWorktree(t.Context(), path, true), RefusedOccupied, "busy")
	requireKept(t, path)
}

func TestDeleteWorktreeTakesAnArchivedSessionsWorktreeAsFree(t *testing.T) {
	shop := newProjectWorkshop(t)
	path := shop.addFreeWorktree(t, "old")
	shop.occupy("old", path)
	shop.occupants[0].Archived = true

	if err := shop.inventory().DeleteWorktree(t.Context(), path, false); err != nil {
		t.Fatal(err)
	}
	requireLost(t, path)
}

func TestDeleteWorktreeKeepsUncommittedChangesUnlessForced(t *testing.T) {
	shop := newProjectWorkshop(t)
	path := shop.addFreeWorktree(t, "dirty")
	if err := os.WriteFile(filepath.Join(path, "draft.txt"), []byte("unsaved"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := shop.inventory().DeleteWorktree(t.Context(), path, false)
	failure, typed := errors.AsType[FailureError](err)
	if !typed || failure.Key != clitext.WorktreeUncommitted {
		t.Fatalf("err = %v, want the uncommitted changes refusal", err)
	}
	requireKept(t, filepath.Join(path, "draft.txt"))

	if err := shop.inventory().DeleteWorktree(t.Context(), path, true); err != nil {
		t.Fatal(err)
	}
	requireLost(t, path)
}

func TestDeleteWorktreeDropsTheRegistrationOfAVanishedFolder(t *testing.T) {
	shop := newProjectWorkshop(t)
	path := shop.addFreeWorktree(t, "vanished")
	shop.occupy("vanished", path)
	shop.occupants[0].Archived = true
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}

	if err := shop.inventory().DeleteWorktree(t.Context(), path, false); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(gitenvtest.Git(t, shop.repo, "worktree", "list", "--porcelain"), path) {
		t.Fatal("the vanished worktree is still registered")
	}
	if !hasBranch(t, shop.repo, sessionBranchOf("vanished")) {
		t.Fatal("the branch of the vanished worktree was deleted")
	}
}

func TestDeleteWorktreeRefusesAVanishedFolderASessionStillHolds(t *testing.T) {
	shop := newProjectWorkshop(t)
	path := shop.addFreeWorktree(t, "lost")
	shop.occupy("lost", path)
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}

	requireRefusal(t, shop.inventory().DeleteWorktree(t.Context(), path, true), RefusedOccupied, "lost")
}

func TestDeleteWorktreeKeepsABrokenFolderUnlessForcedAndNeverEmptiesOne(t *testing.T) {
	shop := newProjectWorkshop(t)
	plain := shop.sessionPath("plain")
	if err := os.MkdirAll(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(plain, "keep.txt")
	if err := os.WriteFile(keep, []byte("not a worktree"), 0o644); err != nil {
		t.Fatal(err)
	}
	shop.occupy("plain", plain)
	shop.occupants[0].Archived = true
	inventory := shop.inventory()

	requireRefusal(t, inventory.DeleteWorktree(t.Context(), plain, false), RefusedBrokenWorktree, plain)
	requireKept(t, keep)
	if err := inventory.DeleteWorktree(t.Context(), plain, true); err == nil {
		t.Fatal("force removed a folder git does not read as a worktree, and that holds files")
	}
	requireKept(t, keep)
}

func newProjectWorkshop(t *testing.T) *workshop {
	t.Helper()
	shop := newWorkshop(t)
	shop.projects = []Project{{Name: "work"}}
	return shop
}

func TestDeleteWorktreeRefusesAnArchivedEntryWhoseFolderIsGoneAndGitDoesNotRegister(t *testing.T) {
	shop := newProjectWorkshop(t)
	path := shop.sessionPath("ghost")
	shop.occupants = append(shop.occupants, Occupant{Session: "ghost", Path: path, Archived: true})

	requireRefusal(t, shop.inventory().DeleteWorktree(t.Context(), path, true), RefusedWorktreePath, path)
}

func TestRemoveAtDropsTheRegistrationOfAVanishedFolderOfAClosedSession(t *testing.T) {
	shop := newProjectWorkshop(t)
	path := shop.addFreeWorktree(t, "closed")
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}

	if err := shop.inventory().checkouts.RemoveAt(t.Context(), shop.repo, path, false); err != nil {
		t.Fatalf("closing a session whose folder is gone: %v", err)
	}
	if strings.Contains(gitenvtest.Git(t, shop.repo, "worktree", "list", "--porcelain"), path) {
		t.Fatal("the vanished worktree is still registered")
	}
}

func TestDeleteWorktreeRefusesAnOrphanHeadWithoutForceAndNamesItsCommit(t *testing.T) {
	shop := newProjectWorkshop(t)
	path := shop.addFreeWorktree(t, "loose")
	commitEmpty(t, path, "only on a branch that is about to go")
	gitenvtest.Git(t, path, "checkout", "-q", "--detach")
	short := strings.TrimSpace(gitenvtest.Git(t, path, "rev-parse", "--short", "HEAD"))
	gitenvtest.Git(t, shop.repo, "branch", "-q", "-D", sessionBranchOf("loose"))

	requireRefusal(t, shop.inventory().DeleteWorktree(t.Context(), path, false), RefusedOrphanCommit, short)
	requireKept(t, path)
	if err := shop.inventory().DeleteWorktree(t.Context(), path, true); err != nil {
		t.Fatalf("force removes the orphan worktree: %v", err)
	}
	requireLost(t, path)
}

func TestDeleteWorktreeKeepsADetachedHeadAnyReferenceReaches(t *testing.T) {
	shop := newProjectWorkshop(t)
	path := shop.addFreeWorktree(t, "detached")
	gitenvtest.Git(t, path, "checkout", "-q", "--detach")

	if err := shop.inventory().DeleteWorktree(t.Context(), path, false); err != nil {
		t.Fatalf("a detached HEAD that main reaches: %v", err)
	}
}

func TestDeleteWorktreeTakesIgnoredFilesWithItWithoutForce(t *testing.T) {
	shop := newProjectWorkshop(t)
	path := shop.addFreeWorktree(t, "ignored")
	exclude := filepath.Join(shop.repo, ".git", "info", "exclude")
	if err := os.WriteFile(exclude, []byte("*.log\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "build.log"), []byte("output"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := shop.inventory().DeleteWorktree(t.Context(), path, false); err != nil {
		t.Fatalf("an ignored file is git's rule, not a refusal: %v", err)
	}
	requireLost(t, path)
}

func TestDeleteWorktreeRefusesASymbolicLinkToAWorktreeAHeldSessionHoldsUnderItsRealPath(t *testing.T) {
	shop := newProjectWorkshop(t)
	path := shop.addFreeWorktree(t, "aliased")
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(path, alias); err != nil {
		t.Fatal(err)
	}
	shop.occupy("aliased", alias)

	requireRefusal(t, shop.inventory().DeleteWorktree(t.Context(), path, true), RefusedOccupied, "aliased")
	requireKept(t, path)
}

type lateOccupants struct {
	Workspaces

	calls     int
	from      int
	occupants []Occupant
}

func (l *lateOccupants) Occupants() []Occupant {
	l.calls++
	if l.calls < l.from {
		return nil
	}
	return l.occupants
}

func TestDeleteWorktreeRechecksHeldUnderItsClaimForASessionRecordedMeanwhile(t *testing.T) {
	shop := newProjectWorkshop(t)
	path := shop.addFreeWorktree(t, "late")
	inv := shop.inventory()
	inv.workspaces = &lateOccupants{Workspaces: inv.workspaces, from: 2, occupants: []Occupant{{Session: "late", Path: path}}}

	requireRefusal(t, inv.DeleteWorktree(t.Context(), path, true), RefusedOccupied, "late")
	requireKept(t, path)
}
