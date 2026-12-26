package manager

import (
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/launchtest"
)

type storedAgents struct{ handler *Handler }

func (a storedAgents) InUse() string {
	return agent.DefaultInUse(a.handler.agents, quietLog())
}

func (a storedAgents) Profile(name string) (launch.Profile, bool) {
	found, known := a.handler.agents.Get(name)
	if !known {
		return launch.Profile{}, false
	}
	return launch.Profile{
		Vendor:         found.Backend,
		Model:          found.Model,
		Account:        found.Account,
		FallbackModel:  found.FallbackModel,
		FallbackVendor: found.FallbackVendor,
		KeepsAccount:   found.AccountFallback == agent.SwitchOff,
	}, true
}

func launchWorld(h *Handler) *launchtest.World {
	world := &launchtest.World{}
	needs := world.Needs("banyan")
	needs.Agents = storedAgents{h}
	h.launch = launch.New(needs)
	return world
}
