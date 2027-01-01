package lifecycle

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/launchtest"
)

var errHiddenAgent = errors.New("the agent is hidden from the person")

type visibilityProjects struct {
	owner Owner
}

func (p visibilityProjects) Named(string) bool { return true }

func (p visibilityProjects) Caller(context.Context) (Owner, error) { return p.owner, nil }

func (visibilityProjects) CheckWriter(context.Context, string) error { return nil }

func (visibilityProjects) HostFor(string, string) (string, error) { return "", nil }

func (visibilityProjects) CheckOn(string, string) error { return nil }

func (visibilityProjects) CheckSession(context.Context, Session) error { return nil }

func (visibilityProjects) CheckMove(context.Context, Session, string) error { return nil }

func (visibilityProjects) CheckJoin(context.Context, string) error { return nil }

type visibilityAgents struct {
	refusedPerson string
	asked         []string
}

func (a *visibilityAgents) Profile(string) (Profile, bool) { return Profile{}, false }

func (a *visibilityAgents) SoulFingerprint(string) (string, error) { return "", nil }

func (a *visibilityAgents) Require(person, name string) error {
	a.asked = append(a.asked, person+"/"+name)
	if person == a.refusedPerson {
		return errHiddenAgent
	}
	return nil
}

func foresightDesk(owner Owner, agents *visibilityAgents, defaultAgent string) *Desk {
	world := &launchtest.World{
		DefaultAgent: defaultAgent,
		Commands:     map[string]string{"banyan": "banyan"},
	}
	return New(Needs{
		Projects: visibilityProjects{owner: owner},
		Agents:   agents,
		Launches: launch.New(world.Needs("banyan")),
	})
}

func TestForeseeRefusesAnAgentHiddenFromTheCaller(t *testing.T) {
	agents := &visibilityAgents{refusedPerson: "sam"}
	desk := foresightDesk(Owner{Person: "sam"}, agents, "")
	_, err := desk.Foresee(t.Context(), launch.Wish{Agent: "scout", Cmd: "banyan"})
	if !errors.Is(err, errHiddenAgent) {
		t.Fatalf("Foresee gave %v, want the visibility refusal", err)
	}
	if len(agents.asked) != 1 || agents.asked[0] != "sam/scout" {
		t.Fatalf("asked %v, want sam/scout", agents.asked)
	}
}

func TestForeseeRefusesTheDefaultAgentHiddenFromTheCaller(t *testing.T) {
	agents := &visibilityAgents{refusedPerson: "sam"}
	desk := foresightDesk(Owner{Person: "sam"}, agents, "scout")
	_, err := desk.Foresee(t.Context(), launch.Wish{Cmd: "banyan"})
	if !errors.Is(err, errHiddenAgent) {
		t.Fatalf("Foresee gave %v, want the visibility refusal for the default agent", err)
	}
	if len(agents.asked) != 1 || agents.asked[0] != "sam/scout" {
		t.Fatalf("asked %v, want sam/scout", agents.asked)
	}
}

func TestForeseeAcceptsAnAgentTheCallerMayUse(t *testing.T) {
	agents := &visibilityAgents{refusedPerson: "someone-else"}
	desk := foresightDesk(Owner{Person: "sam"}, agents, "")
	runtime, err := desk.Foresee(t.Context(), launch.Wish{Agent: "scout", Cmd: "banyan"})
	if err != nil {
		t.Fatalf("Foresee gave %v, want nil", err)
	}
	if runtime.Agent != "scout" {
		t.Fatalf("runtime agent = %q, want scout", runtime.Agent)
	}
}
