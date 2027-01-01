package coordination

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

var errAgentHidden = errors.New("agent hidden from this person")

func hideFrom(person string) func(string, string) error {
	return func(asker, _ string) error {
		if asker == person {
			return errAgentHidden
		}
		return nil
	}
}

func TestDelegateRefusedWhenTheLeadsPersonCannotUseTheAgent(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true,
		[]Session{{Name: "lead", Person: "bob", Project: "proj", Worktree: "/wt/lead"}}, &seeded)
	c.Agents = fakeAgents{known: map[string]bool{"scripter": true}, refuse: hideFrom("bob")}

	if _, err := c.Delegate(t.Context(), gateway.DelegateRequest{FromSession: "lead", ToAgent: "scripter", Task: "écris"}); !errors.Is(err, errAgentHidden) {
		t.Fatalf("delegate = %v, want the refusal of the agent", err)
	}
	if cr.spec.Name != "" || len(seeded) != 0 {
		t.Fatalf("a worker was opened for a refused person: %+v, seeded %v", cr.spec, seeded)
	}
}

func TestDelegateAcceptedWhenTheLeadsPersonCanUseTheAgent(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true,
		[]Session{{Name: "lead", Person: "alice", Project: "proj", Worktree: "/wt/lead"}}, &seeded)
	c.Agents = fakeAgents{known: map[string]bool{"scripter": true}, refuse: hideFrom("bob")}

	if _, err := c.Delegate(t.Context(), gateway.DelegateRequest{FromSession: "lead", ToAgent: "scripter", Task: "écris"}); err != nil {
		t.Fatalf("delegate: %v", err)
	}
}

func TestHandoffRefusedWhenTheSourcePersonCannotUseTheAgent(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true,
		[]Session{{Name: "src", Person: "bob", Project: "proj", Worktree: "/wt/src"}}, &seeded)
	c.Agents = fakeAgents{known: map[string]bool{"scripter": true}, refuse: hideFrom("bob")}

	if _, err := c.Handoff(t.Context(), gateway.HandoffRequest{FromSession: "src", ToAgent: "scripter", Task: "écris"}); !errors.Is(err, errAgentHidden) {
		t.Fatalf("handoff = %v, want the refusal of the agent", err)
	}
	if cr.spec.Name != "" {
		t.Fatalf("a session was opened for a refused person: %+v", cr.spec)
	}
}

func TestFanOutRefusedWhenTheLeadsPersonCannotUseTheAgent(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true,
		[]Session{{Name: "lead", Person: "bob", Project: "proj", Worktree: "/wt/lead"}}, &seeded)
	c.Agents = fakeAgents{known: map[string]bool{"scripter": true}, refuse: hideFrom("bob")}

	if _, err := c.FanOut(t.Context(), gateway.FanOutRequest{FromSession: "lead", ToAgent: "scripter", Tasks: []string{"écris"}}); !errors.Is(err, errAgentHidden) {
		t.Fatalf("fan out = %v, want the refusal of the agent", err)
	}
	if cr.spec.Name != "" || len(seeded) != 0 {
		t.Fatalf("workers were opened for a refused person: %+v, seeded %v", cr.spec, seeded)
	}
}

func TestRouteRefusedWhenTheChosenAgentIsHiddenFromTheLeadsPerson(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true,
		[]Session{{Name: "lead", Person: "bob", Project: "proj", Worktree: "/wt/lead"}}, &seeded)
	c.Agents = fakeAgents{
		known:  map[string]bool{"scripter": true},
		roster: []Agent{{Name: "scripter", Tags: []string{"script"}}},
		refuse: hideFrom("bob"),
	}

	if _, _, err := c.Route(t.Context(), gateway.RouteRequest{FromSession: "lead", Task: "un script"}); !errors.Is(err, errAgentHidden) {
		t.Fatalf("route = %v, want the refusal of the chosen agent", err)
	}
	if cr.spec.Name != "" || len(seeded) != 0 {
		t.Fatalf("a worker was opened for a refused person: %+v, seeded %v", cr.spec, seeded)
	}
}
