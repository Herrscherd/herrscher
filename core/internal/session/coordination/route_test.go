package coordination

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
)

func TestRoutePicksAndDelegates(t *testing.T) {
	seeded := make(map[string]string)
	c := newCoordinator(
		&fakeCreator{},
		fakeAgents{roster: []Agent{
			{Name: "netter", Tags: []string{"network"}},
			{Name: "scripter", Tags: []string{"lua"}},
		}},
		&fakeWorktrees{clean: true, branches: make(map[string]bool)},
		fakeSessions{list: []Session{
			{Name: "lead", Worktree: "/wt/lead", Project: "p"},
		}},
		&fakeCloser{},
		func(session, task string, _ backlog.Handoff) bool { seeded[session] = task; return true },
	)
	agentName, session, err := c.Route(t.Context(), contracts.RouteRequest{
		FromSession: "lead", Task: "un module network",
	})
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if agentName != "netter" {
		t.Fatalf("chose %q, want netter", agentName)
	}
	if session != "lead-netter" {
		t.Fatalf("session = %q, want lead-netter", session)
	}
	if seeded[session] != "un module network" {
		t.Fatalf("worker not seeded the task: %v", seeded)
	}
}

func TestRouteEmptyTaskRefused(t *testing.T) {
	c := newCoordinator(&fakeCreator{}, fakeAgents{}, &fakeWorktrees{clean: true},
		fakeSessions{list: []Session{{Name: "lead", Worktree: "/wt/lead"}}},
		&fakeCloser{}, func(string, string, backlog.Handoff) bool { return true })
	if _, _, err := c.Route(t.Context(), contracts.RouteRequest{FromSession: "lead", Task: "  "}); err == nil {
		t.Fatal("Route empty task = nil err, want refusal")
	}
}

func TestRouteLeadNotFound(t *testing.T) {
	c := newCoordinator(&fakeCreator{},
		fakeAgents{roster: []Agent{{Name: "netter", Tags: []string{"network"}}}},
		&fakeWorktrees{clean: true}, fakeSessions{}, &fakeCloser{},
		func(string, string, backlog.Handoff) bool { return true })
	if _, _, err := c.Route(t.Context(), contracts.RouteRequest{FromSession: "ghost", Task: "network"}); err == nil {
		t.Fatal("Route unknown lead = nil err, want refusal")
	}
}

func TestRouteNoMatchRefused(t *testing.T) {
	c := newCoordinator(&fakeCreator{},
		fakeAgents{roster: []Agent{{Name: "scripter", Tags: []string{"lua"}}}},
		&fakeWorktrees{clean: true, branches: make(map[string]bool)},
		fakeSessions{list: []Session{{Name: "lead", Worktree: "/wt/lead"}}},
		&fakeCloser{}, func(string, string, backlog.Handoff) bool { return true })
	if _, _, err := c.Route(t.Context(), contracts.RouteRequest{FromSession: "lead", Task: "de la doc markdown"}); err == nil {
		t.Fatal("Route no match = nil err, want refusal")
	}
}

func TestRouteDirtyLeadSpawnsNone(t *testing.T) {
	seeded := make(map[string]string)
	c := newCoordinator(&fakeCreator{},
		fakeAgents{roster: []Agent{{Name: "netter", Tags: []string{"network"}}}},
		&fakeWorktrees{clean: false},
		fakeSessions{list: []Session{{Name: "lead", Worktree: "/wt/lead"}}},
		&fakeCloser{}, func(session, task string, _ backlog.Handoff) bool { seeded[session] = task; return true })
	if _, _, err := c.Route(t.Context(), contracts.RouteRequest{FromSession: "lead", Task: "network"}); err == nil {
		t.Fatal("Route dirty lead = nil err, want refusal")
	}
	if len(seeded) != 0 {
		t.Fatalf("dirty lead seeded a worker: %v", seeded)
	}
}
