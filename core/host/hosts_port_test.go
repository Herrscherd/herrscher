package host

import (
	"context"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
)

const testPinnedKey = "SHA256:0123456789abcdefghijklmnopqrstuvwxyzABCDEFG"

func pinnedForTest(h fleet.Host) fleet.Host {
	if h.HostKey == "" {
		h.HostKey = testPinnedKey
	}
	if h.KnownHosts == "" {
		h.KnownHosts = "/nowhere/known_hosts"
	}
	return h
}

func provisioned(name string) fleet.Host {
	return pinnedForTest(fleet.Host{AllProjects: true, Name: name, SSH: "me@" + name, Workspace: "/srv/work", Bin: "/srv/bin/herrscher"})
}

func unknownVersion() string { return "" }

func placerOver(store *state.State, placement *fleet.Placement) hostview.Placer {
	return newHostPlacer(clitext.NewMessages(), store, placement, "inst", nil, agent.Workspaces{})
}

func placerWithLayout(t *testing.T, h fleet.Host, sourceVersion string, layout RuntimeLayout) hostview.Placer {
	t.Helper()
	store := storeWithHost(t, h)
	return placerOver(store, fleet.NewPlacement(fleet.PlacementNeeds{
		Hosts:     store,
		Connect:   testHostDialer(layout).SSH,
		Verify:    func(context.Context, runner.SSH, string, string) error { return nil },
		Version:   func() string { return sourceVersion },
		LocalCopy: hostview.LocalCopyIn(store),
		WaitLimit: time.Minute,
		Poll:      time.Millisecond,
	}))
}

func productionPlacerWithLayout(t *testing.T, h fleet.Host, layout RuntimeLayout) hostview.Placer {
	t.Helper()
	store := storeWithHost(t, h)
	return placerOver(store, hostview.NewPlacement(store, testHostDialer(layout), unknownVersion))
}

func storeWithHost(t *testing.T, h fleet.Host) *state.State {
	t.Helper()
	store := state.NewState(t.TempDir() + "/s.json")
	if err := store.AddHost(h); err != nil {
		t.Fatal(err)
	}
	return store
}
