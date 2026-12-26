package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type branchOfWTC struct {
	*fakeWTC

	branchOf map[string]string
}

func (f branchOfWTC) BranchAt(ctx context.Context, path string) (string, error) {
	if branch, ok := f.branchOf[path]; ok {
		return branch, nil
	}
	return f.fakeWTC.BranchAt(ctx, path)
}

func TestHandoffBasesBOnTheBranchChosenAtCreation(t *testing.T) {
	cr := &fakeCreator{}
	seed := func(string, string, backlog.Handoff) bool { return true }
	wtc := branchOfWTC{fakeWTC: &fakeWTC{clean: true}, branchOf: map[string]string{"/wt/alpha": "feat/custom"}}
	c := newCoordinator(clitext.NewMessages(), cr, fakeAgents{known: map[string]bool{"scripter": true}}, wtc,
		fakeSessions{list: []state.Session{{Name: "alpha", Project: "game", Worktree: "/wt/alpha"}}}, &fakeCloser{}, seed)

	if _, err := c.Handoff(context.Background(), contracts.HandoffRequest{
		FromSession: "alpha", ToAgent: "scripter", Task: "finir le module",
	}); err != nil {
		t.Fatalf("handoff: %v", err)
	}
	if cr.spec.Base != "feat/custom" {
		t.Fatalf("B based on %q, want the branch chosen at creation feat/custom", cr.spec.Base)
	}
}
