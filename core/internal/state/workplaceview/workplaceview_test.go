package workplaceview_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/workplaceview"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

func TestMain(m *testing.M) {
	os.Exit(gitenvtest.RunMain(m))
}

type localHosts struct {
	worktrees workplaceview.Worktrees
	root      string
}

func (h localHosts) Worktrees(string) (workplaceview.Worktrees, error) { return h.worktrees, nil }

func (h localHosts) Workspace(string) (string, error) { return h.root, nil }

func (localHosts) EnsureProject(context.Context, string, string, string) error { return nil }

func machineOver(t *testing.T) (workplace.Machine, string) {
	t.Helper()
	root := t.TempDir()
	machine, err := workplaceview.Machines{Hosts: localHosts{worktree.NewWorktreer(clitext.NewMessages(), "inst"), root}}.On("")
	if err != nil {
		t.Fatal(err)
	}
	return machine, root
}

func repository(t *testing.T) (workplace.Machine, string) {
	t.Helper()
	machine, root := machineOver(t)
	directory := filepath.Join(root, "app")
	if err := os.MkdirAll(directory, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init"}, {"config", "user.email", "t@example.com"}, {"config", "user.name", "t"}, {"commit", "--allow-empty", "-m", "init"}, {"branch", "taken"}} {
		gitenvtest.Git(t, directory, args...)
	}
	return machine, directory
}

func TestAHeldFolderIsReservedInTheWordsOfThePlacement(t *testing.T) {
	machine, root := machineOver(t)
	folder := machine.CopyPath(filepath.Join(root, "app"), "demo")
	release, err := machine.Reserve(folder)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = machine.Reserve(folder); !errors.Is(err, workplace.ErrReserved) || !errors.Is(err, worktree.ErrClaimed) {
		t.Fatalf("second reservation = %v, want ErrReserved over ErrClaimed", err)
	}
	release()
	again, err := machine.Reserve(folder)
	if err != nil {
		t.Fatalf("reservation after the release: %v", err)
	}
	again()
}

func TestABranchAlreadyThereIsRefusedInTheWordsOfThePlacement(t *testing.T) {
	machine, directory := repository(t)
	_, err := machine.Checkout(t.Context(), workplace.Asked{Directory: directory, Session: "demo", Branch: "taken"})
	if _, refused := errors.AsType[*worktree.RefusedError](err); !refused || !errors.Is(err, workplace.ErrBranchExists) {
		t.Fatalf("checkout = %v, want ErrBranchExists over the git refusal", err)
	}
}

func TestACopyIsMadeOnItsBranchThenTakenBack(t *testing.T) {
	machine, directory := repository(t)
	copied, err := machine.Checkout(t.Context(), workplace.Asked{Directory: directory, Session: "demo", Branch: "feature/r"})
	if err != nil {
		t.Fatal(err)
	}
	if copied.Path != machine.CopyPath(directory, "demo") || copied.Created.Name != "feature/r" || copied.Created.Start == "" {
		t.Fatalf("checkout = %+v, want the copy of demo on the new branch feature/r", copied)
	}
	if branch, readErr := machine.BranchAt(t.Context(), copied.Path); readErr != nil || branch != "feature/r" {
		t.Fatalf("branch of the copy = %q, %v, want feature/r", branch, readErr)
	}
	if !machine.Exists(t.Context(), directory, "demo") {
		t.Fatal("the copy just made is not seen")
	}
	if err := machine.Remove(t.Context(), directory, copied.Path, false); err != nil {
		t.Fatal(err)
	}
	if err := machine.DropBranch(t.Context(), directory, copied.Created); err != nil {
		t.Fatal(err)
	}
	if left := gitenvtest.Git(t, directory, "branch", "--list", "feature/r"); left != "" {
		t.Fatalf("branch %q left after the drop", left)
	}
}

func TestAFolderOutsideTheSessionsIsUnmanaged(t *testing.T) {
	machine, directory := repository(t)
	outside := t.TempDir()
	if err := machine.Remove(t.Context(), directory, outside, true); !errors.Is(err, workplace.ErrUnmanaged) || !errors.Is(err, worktree.ErrOutsideRoot) {
		t.Fatalf("remove = %v, want ErrUnmanaged over ErrOutsideRoot", err)
	}
}

func TestAScratchFolderSaysWhetherItWasThere(t *testing.T) {
	machine, root := machineOver(t)
	for _, wanted := range []bool{false, true} {
		folder, reused, err := machine.Scratch(root, "demo")
		if err != nil || reused != wanted || folder != machine.ScratchPath(root, "demo") {
			t.Fatalf("scratch = %q reused %v, %v, want reused %v", folder, reused, err, wanted)
		}
	}
	if err := machine.RemoveScratch(root, machine.ScratchPath(root, "demo")); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyAnotherSessionOfTheSameHostHoldsAFolder(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "beta", Worktree: "/wt/shared/"}, nil); err != nil {
		t.Fatal(err)
	}
	sessions := workplaceview.Sessions{Store: store}
	if holder, held := sessions.Holding("alpha", "", "/wt/shared"); !held || holder != (workplace.Holder{Session: "beta", Folder: "/wt/shared/"}) {
		t.Fatalf("holder = %+v, %v, want beta with the folder as it records it", holder, held)
	}
	for _, asked := range [][3]string{{"beta", "", "/wt/shared"}, {"alpha", "box", "/wt/shared"}, {"alpha", "", "/wt/other"}} {
		if holder, held := sessions.Holding(asked[0], asked[1], asked[2]); held {
			t.Fatalf("Holding(%v) = %+v, want none", asked, holder)
		}
	}
	if sessions.File() != store.Path() {
		t.Fatalf("file = %q, want %q", sessions.File(), store.Path())
	}
}

func TestAProjectNotRegisteredHasOneRepositoryOfItsName(t *testing.T) {
	view := workplaceview.Projects{Store: state.NewState(filepath.Join(t.TempDir(), "state.json"))}
	for _, asked := range []string{"", "app"} {
		if got, err := view.Repository("app", asked); err != nil || got != "app" {
			t.Fatalf("Repository(app, %q) = %q, %v, want app", asked, got, err)
		}
	}
	if _, err := view.Repository("app", "other"); err == nil {
		t.Fatal("a repository of another name was accepted")
	} else if _, foreign := errors.AsType[*projects.RepoNotInProjectError](err); !foreign {
		t.Fatalf("refusal = %v, want RepoNotInProjectError", err)
	}
}
