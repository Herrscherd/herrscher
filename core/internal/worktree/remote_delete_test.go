package worktree

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

type oneHost struct {
	name   string
	remote *Remote
}

func (h oneHost) Names() []string { return []string{h.name} }

func (h oneHost) List(ctx context.Context, _ string, projects []string) ([]byte, error) {
	return h.remote.ListWorktrees(ctx, projects)
}

func (h oneHost) RemoveAt(ctx context.Context, _, repo, path string, force bool) error {
	return h.remote.RemoveAt(ctx, repo, path, force)
}

func inventoryOnHost(occupants []Occupant) *Inventory {
	return NewInventory(InventoryNeeds{
		Workspaces: &fakeWorkspaces{root: "/srv/work", occupants: occupants},
		Checkouts:  NewWorktreer(clitext.NewMessages(), "inst"),
	})
}

func TestDeleteOnHostRefusesASessionHeldThere(t *testing.T) {
	path := "/srv/work/.herrscher-sessions/inst/s1"
	f := &fakeCommander{stdout: `{"removed":true}`}
	inventory := inventoryOnHost([]Occupant{{Session: "s1", Host: "alpha", Path: path}})

	err := inventory.DeleteOnHost(context.Background(), oneHost{name: "alpha", remote: NewRemote(clitext.NewMessages(), f, "hs", "inst")}, "alpha", path, false)
	refused, ok := errors.AsType[*RefusedError](err)
	if !ok || refused.Refusal != RefusedOccupied {
		t.Fatalf("err = %v, want the occupied refusal", err)
	}
	if len(f.seen) != 0 {
		t.Fatalf("the host was asked to remove a held worktree: %v", f.seen)
	}
}

func TestDeleteOnHostDoesNotTakeAHeldPathOfAnotherHost(t *testing.T) {
	path := "/srv/work/.herrscher-sessions/inst/s1"
	f := &fakeCommander{stdout: `{"removed":true}`}
	inventory := inventoryOnHost([]Occupant{{Session: "s1", Host: "beta", Path: path}})

	if err := inventory.DeleteOnHost(context.Background(), oneHost{name: "alpha", remote: NewRemote(clitext.NewMessages(), f, "hs", "inst")}, "alpha", path, false); err != nil {
		t.Fatalf("a session of beta refused the worktree of alpha: %v", err)
	}
}

func TestDeleteOnHostRefusesAPathOutsideTheSessionsFolder(t *testing.T) {
	f := &fakeCommander{stdout: `{"removed":true}`}
	inventory := inventoryOnHost(nil)

	err := inventory.DeleteOnHost(context.Background(), oneHost{name: "alpha", remote: NewRemote(clitext.NewMessages(), f, "hs", "inst")}, "alpha", "/srv/work/elsewhere/s1", false)
	if err == nil {
		t.Fatal("want a refusal for a path outside the sessions folder")
	}
	if len(f.seen) != 0 {
		t.Fatalf("the host was asked to remove a path outside its sessions folder: %v", f.seen)
	}
}

func TestDeleteOnHostReportsTheRemoteRefusalWithoutForce(t *testing.T) {
	path := "/srv/work/.herrscher-sessions/inst/s1"
	f := &fakeCommander{fail: true}
	inventory := inventoryOnHost(nil)

	err := inventory.DeleteOnHost(context.Background(), oneHost{name: "alpha", remote: NewRemote(clitext.NewMessages(), f, "hs", "inst")}, "alpha", path, false)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v, want the remote refusal", err)
	}
	if slices.Contains(f.seen[0], "--force") {
		t.Fatalf("argv forces the removal: %v", f.seen[0])
	}
}

func TestDeleteOnHostPassesAPathWithSpacesAndShellCharactersVerbatim(t *testing.T) {
	repo := "/srv/my work;$(id)"
	dir := "s 1 `x` $(y)"
	path := repo + "/.herrscher-sessions/inst/" + dir
	f := &fakeCommander{stdout: `{"removed":true}`}
	inventory := inventoryOnHost(nil)

	if err := inventory.DeleteOnHost(context.Background(), oneHost{name: "alpha", remote: NewRemote(clitext.NewMessages(), f, "hs", "inst")}, "alpha", path, true); err != nil {
		t.Fatal(err)
	}
	argv := f.seen[0]
	for _, want := range []string{repo, dir, "--force"} {
		if !slices.Contains(argv, want) {
			t.Fatalf("argv %q does not carry %q as one argument", argv, want)
		}
	}
}
