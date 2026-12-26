package manager

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/workplaceview"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/launchtest"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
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

func handlerOver(t *testing.T, homes *home.Desk, sup supervisor, wt workplaceview.Worktrees, st *state.State) *Handler {
	t.Helper()
	hosts := &hostsByName{remoteHosts: unknownHosts{}, st: st, local: wt}
	h := NewHandler(clitext.NewMessages(), homes, sup, nil, hosts, agent.NewStore(t.TempDir()), st, nil, noCallGated("agent exposes no permission hook"), t.TempDir(), []string{"chat"}, nil, transcripts.NewCache(quietLog()))
	h.folders = foldersOf(t, h)
	h.places = placesOver(h, hosts, &fakeForge{})
	launchWorld(h)
	return h
}
