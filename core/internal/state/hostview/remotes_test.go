package hostview_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

func newTestRemotes(t *testing.T) hostview.Remotes {
	t.Helper()
	return hostview.Remotes{Placer: placerOver(t, storeWith(t, provisioned("beta"), provisioned("alpha")), "")}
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
