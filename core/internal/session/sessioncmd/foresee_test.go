package sessioncmd

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
)

func TestTheForeseenRuntimeIsTheOneACreationSettlesOn(t *testing.T) {
	h, _, st := forumHandler(t)
	world := launchWorld(h)
	world.Commands = map[string]string{"banyan": "banyan", "cypress": "cypress"}
	store := agent.NewStore(t.TempDir())
	h.agents = store
	for _, spec := range []agent.CreateSpec{{Name: "plain"}, {Name: "commanded", Cmd: "cypress --fast"}, {Name: "named", Backend: "acacia"}} {
		_, err := store.Create(spec)
		must(t, err)
	}
	must(t, store.SetDefault("commanded"))
	for asked, want := range map[string]launch.Runtime{
		"":      {Agent: "commanded", Vendor: "cypress"},
		"plain": {Agent: "plain", Vendor: "banyan"},
		"named": {Agent: "named", Vendor: "acacia"},
	} {
		foreseen, err := h.needs().Desk.Foresee(localCtx(), launch.Wish{Agent: asked})
		must(t, err)
		if foreseen.Agent != want.Agent || foreseen.Vendor != want.Vendor {
			t.Fatalf("agent %q foreseen on %+v, want %+v", asked, foreseen, want)
		}
		created := createdSession(t, h, st, args("name", "session-"+want.Agent, "agent", asked, "approvals", "ask"))
		if created.Agent != want.Agent || created.Vendor != want.Vendor {
			t.Fatalf("agent %q created on %s and %s, want %+v", asked, created.Agent, created.Vendor, want)
		}
	}
}
