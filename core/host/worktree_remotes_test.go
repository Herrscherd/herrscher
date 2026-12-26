package host

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

func newTestRemotes(t *testing.T) hostRemotes {
	t.Helper()
	store, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"beta", "alpha"} {
		if err := store.AddHost(fleet.Host{Name: name, SSH: "me@" + name, Workspace: "/srv/work"}); err != nil {
			t.Fatal(err)
		}
	}
	return hostRemotes{placer: hostPlacer{placement: fleet.NewPlacement(fleet.PlacementNeeds{Hosts: store})}, store: store}
}

func TestRemotesNamesTheDeclaredHostsInOrder(t *testing.T) {
	if got := newTestRemotes(t).Names(); !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("Names = %v, want [alpha beta]", got)
	}
}

func TestRemotesRefusesAnUndeclaredHost(t *testing.T) {
	remotes := newTestRemotes(t)
	_, listErr := remotes.List(t.Context(), "ghost", worktree.Holdings{})
	discardErr := remotes.Discard(t.Context(), "ghost", worktree.Holdings{}, "/srv/work/x", false)
	for verb, err := range map[string]error{"List": listErr, "Discard": discardErr} {
		if missing, ok := errors.AsType[*fleet.NotFoundError](err); !ok || missing.Name != "ghost" {
			t.Errorf("%s = %v, want the refusal of an undeclared host", verb, err)
		}
	}
}
