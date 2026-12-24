package worktree

import (
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

const fixtureInstance = "ab12"

type fakeWorkspaces struct {
	root      string
	projects  []Project
	occupants []Occupant
	refusal   error
}

func (f *fakeWorkspaces) Root() string { return f.root }

func (f *fakeWorkspaces) Folder(name string) (string, bool) {
	if f.root == "" || name == "" || strings.HasPrefix(name, ".") || filepath.Base(name) != name {
		return "", false
	}
	return filepath.Join(f.root, name), true
}

func (f *fakeWorkspaces) CheckRepository(string, string) error { return f.refusal }

func (f *fakeWorkspaces) Projects() []Project { return f.projects }

func (f *fakeWorkspaces) Occupants() []Occupant { return f.occupants }

type workshop struct {
	*fakeWorkspaces

	repo string
	log  *slog.Logger
}

func newWorkshop(t *testing.T) *workshop {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	shop := &workshop{fakeWorkspaces: &fakeWorkspaces{root: root}, log: slog.New(slog.DiscardHandler)}
	shop.repo = shop.addRepository(t, "work", "main")
	return shop
}

func (w *workshop) addRepository(t *testing.T, name, branch string) string {
	t.Helper()
	return newRepositoryAt(t, filepath.Join(w.root, name), branch)
}

func newRepositoryAt(t *testing.T, repo, branch string) string {
	t.Helper()
	gitenvtest.Git(t, filepath.Dir(repo), "init", "-q", "-b", branch, repo)
	gitenvtest.Git(t, repo, "config", "user.name", "fixture")
	gitenvtest.Git(t, repo, "config", "user.email", "fixture@example.invalid")
	commitEmpty(t, repo, "first")
	return repo
}

func commitEmpty(t *testing.T, dir, message string) {
	t.Helper()
	gitenvtest.Git(t, dir, "commit", "-q", "--allow-empty", "-m", message)
}

func (w *workshop) inventory() *Inventory {
	return NewInventory(InventoryNeeds{
		Workspaces: w.fakeWorkspaces,
		Checkouts:  NewWorktreer(clitext.NewMessages(), fixtureInstance),
		Log:        w.log,
	})
}

func (w *workshop) sessionPath(name string) string {
	return filepath.Join(w.repo, ".herrscher-sessions", fixtureInstance, name)
}

func (w *workshop) addFreeWorktree(t *testing.T, name string) string {
	t.Helper()
	path := w.sessionPath(name)
	gitenvtest.Git(t, w.repo, "worktree", "add", "-q", "-b", sessionBranchOf(name), path, "main")
	return path
}

func (w *workshop) addOccupiedWorktree(t *testing.T, name string) string {
	t.Helper()
	path := w.addFreeWorktree(t, name)
	w.occupy(name, path)
	return path
}

func (w *workshop) occupy(session, path string) {
	w.occupants = append(w.occupants, Occupant{Session: session, Path: path})
}

func sessionBranchOf(name string) string {
	return "session/" + fixtureInstance + "/" + name
}

func (w *workshop) addUnmergedBranch(t *testing.T, name string) {
	t.Helper()
	gitenvtest.Git(t, w.repo, "checkout", "-q", "-b", name)
	commitEmpty(t, w.repo, "on "+name)
	gitenvtest.Git(t, w.repo, "checkout", "-q", "main")
}

func loseDefaultBranch(t *testing.T, repo string) {
	t.Helper()
	gitenvtest.Git(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/gone")
}

func hasBranch(t *testing.T, repo, name string) bool {
	t.Helper()
	return gitenvtest.Git(t, repo, "for-each-ref", "refs/heads/"+name) != ""
}

func requireRefusal(t *testing.T, err error, refusal Refusal, subject string) {
	t.Helper()
	refused, ok := errors.AsType[*RefusedError](err)
	if !ok || refused.Refusal != refusal || refused.Subject != subject {
		t.Fatalf("err = %v, want %q refused: %s", err, subject, refusal)
	}
}

func putGitInFront(t *testing.T, script func(git string) string) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\n"+script(git)), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}
