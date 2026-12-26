package coordination

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
)

func TestHandoffCreatesBOnABranchAndSeeds(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true,
		[]Session{{Name: "alpha", Project: "game", Worktree: "/wt/alpha"}}, &seeded)

	name, err := c.Handoff(t.Context(), contracts.HandoffRequest{
		FromSession: "alpha", ToAgent: "scripter", Task: "finir le module",
	})
	if err != nil {
		t.Fatalf("handoff: %v", err)
	}
	if cr.spec.Base != "session/alpha" {
		t.Fatalf("B not based on A's branch: %q", cr.spec.Base)
	}
	if cr.spec.Agent != "scripter" || cr.spec.Project != "game" {
		t.Fatalf("bad spec: %+v", cr.spec)
	}
	if len(seeded) != 1 || !strings.HasSuffix(seeded[0], "|finir le module") {
		t.Fatalf("task not seeded: %v", seeded)
	}
	if seeded[0] != name+"|finir le module" {
		t.Fatalf("seed targeted wrong session: %v (name=%s)", seeded, name)
	}
}

func TestHandoffStartsFromTheBranchChosenForTheSource(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true,
		[]Session{{Name: "alpha", Project: "game", Worktree: "/wt/alpha"}}, &seeded)
	worktreesOf(t, c).branchAt = map[string]string{"/wt/alpha": "feat/custom"}

	if _, err := c.Handoff(t.Context(), contracts.HandoffRequest{FromSession: "alpha", ToAgent: "scripter", Task: "finir le module"}); err != nil {
		t.Fatalf("handoff: %v", err)
	}
	if cr.spec.Base != "feat/custom" {
		t.Fatalf("B based on %q, want the branch chosen at creation feat/custom", cr.spec.Base)
	}
}

func TestHandoffUnknownAgent(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, nil, true,
		[]Session{{Name: "alpha", Worktree: "/wt/alpha"}}, &seeded)
	if _, err := c.Handoff(t.Context(), contracts.HandoffRequest{
		FromSession: "alpha", ToAgent: "ghost", Task: "x",
	}); err == nil {
		t.Fatal("expected error for unknown agent")
	}
	if cr.spec.Name != "" {
		t.Fatal("no session should have been created")
	}
}

func TestHandoffDirtySourceRefused(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, false,
		[]Session{{Name: "alpha", Worktree: "/wt/alpha"}}, &seeded)
	if _, err := c.Handoff(t.Context(), contracts.HandoffRequest{
		FromSession: "alpha", ToAgent: "scripter", Task: "x",
	}); err == nil {
		t.Fatal("expected refusal for dirty source worktree")
	}
	if cr.spec.Name != "" {
		t.Fatal("no session should have been created")
	}
}

func TestHandoffUnknownSource(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true, nil, &seeded)
	if _, err := c.Handoff(t.Context(), contracts.HandoffRequest{
		FromSession: "ghost", ToAgent: "scripter", Task: "x",
	}); err == nil {
		t.Fatal("expected error for missing source session")
	}
	if cr.spec.Name != "" {
		t.Fatal("no session should have been created")
	}
}

func TestHandoffPicksFreeNameWhenBranchExists(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	branches := map[string]bool{"session/alpha-scripter": true}
	c := newTestCoordinatorFull(cr, []string{"scripter"}, true,
		[]Session{{Name: "alpha", Project: "game", Worktree: "/wt/alpha"}}, &seeded, branches, &fakeCloser{})

	name, err := c.Handoff(t.Context(), contracts.HandoffRequest{
		FromSession: "alpha", ToAgent: "scripter", Task: "finir le module",
	})
	if err != nil {
		t.Fatalf("handoff: %v", err)
	}
	if name != "alpha-scripter-2" {
		t.Fatalf("expected collision-free name alpha-scripter-2, got %q", name)
	}
	if cr.spec.Name != "alpha-scripter-2" {
		t.Fatalf("B not created with collision-free name: %q", cr.spec.Name)
	}
	if len(seeded) != 1 || seeded[0] != "alpha-scripter-2|finir le module" {
		t.Fatalf("seed did not target collision-free name: %v", seeded)
	}
}

func TestHandoffRollsBackOnSeedTimeout(t *testing.T) {
	cr := &fakeCreator{}
	closer := &fakeCloser{}
	km := map[string]bool{"scripter": true}
	seedFunc := func(_, _ string, _ backlog.Handoff) bool { return false }
	c := newCoordinator(cr, fakeAgents{known: km}, &fakeWorktrees{clean: true}, fakeSessions{list: []Session{
		{Name: "alpha", Project: "game", Worktree: "/wt/alpha"},
	}}, closer, seedFunc)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	name, err := c.Handoff(ctx, contracts.HandoffRequest{
		FromSession: "alpha", ToAgent: "scripter", Task: "finir le module",
	})
	if err == nil {
		t.Fatal("expected error for seed timeout")
	}
	if name != "" {
		t.Fatalf("expected empty name on rollback, got %q", name)
	}
	if len(closer.closed) != 1 || closer.closed[0] != "alpha-scripter" {
		t.Fatalf("expected rollback close of alpha-scripter, got %v", closer.closed)
	}
}
