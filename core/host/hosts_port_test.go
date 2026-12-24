package host

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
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

func placerOver(store *state.State, placement *fleet.Placement) hostPlacer {
	return newHostPlacer(clitext.NewMessages(), store, placement, "inst", nil, agent.Workspaces{})
}

func placerWith(t *testing.T, h fleet.Host, sourceVersion string) hostPlacer {
	t.Helper()
	return placerWithLayout(t, pinnedForTest(h), sourceVersion, testRuntime(t))
}

func placerWithLayout(t *testing.T, h fleet.Host, sourceVersion string, layout RuntimeLayout) hostPlacer {
	t.Helper()
	store := storeWithHost(t, h)
	return placerOver(store, fleet.NewPlacement(fleet.PlacementNeeds{
		Hosts:     store,
		Connect:   testHostDialer(layout).SSH,
		Verify:    func(context.Context, runner.SSH, string, string) error { return nil },
		Version:   func() string { return sourceVersion },
		LocalCopy: localCopyIn(store),
		WaitLimit: time.Minute,
		Poll:      time.Millisecond,
	}))
}

func productionPlacerWithLayout(t *testing.T, h fleet.Host, layout RuntimeLayout) hostPlacer {
	t.Helper()
	store := storeWithHost(t, h)
	return placerOver(store, newPlacement(store, testHostDialer(layout), unknownVersion))
}

func storeWithHost(t *testing.T, h fleet.Host) *state.State {
	t.Helper()
	store := state.NewState(t.TempDir() + "/s.json")
	if err := store.AddHost(h); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestPlacerTakesTheEmptyHostForThisMachine(t *testing.T) {
	p := placerWith(t, provisioned("build1"), "")
	workspace, err := p.Workspace("")
	if err != nil || workspace != p.st.WorkspaceRoot() {
		t.Fatalf("workspace of this machine = %q, %v, want %q", workspace, err, p.st.WorkspaceRoot())
	}
	if _, err := p.Ready(t.Context(), ""); err != nil {
		t.Fatalf("this machine is always ready, got %v", err)
	}
	if _, err := p.ReadyForSession(t.Context(), "", "demo", "app"); err != nil {
		t.Fatalf("this machine is always ready for a session, got %v", err)
	}
	if err := p.CheckProject("", "app"); err != nil {
		t.Fatalf("this machine runs every project, got %v", err)
	}
	if err := p.EnsureProject(t.Context(), "", "app", "/w/app"); err != nil {
		t.Fatalf("the workspace of the daemon needs no clone, got %v", err)
	}
}

func TestPlacerStillServesTheSessionsOfADriftedHost(t *testing.T) {
	drifted := provisioned("build1")
	drifted.Version = "abc1234"
	p := placerWith(t, drifted, "def5678")
	if _, err := p.Ready(t.Context(), "build1"); err == nil {
		t.Fatal("a host that runs another build must take no new session")
	}
	if _, err := p.Worktrees("build1"); err != nil {
		t.Fatalf("a drifted host must still answer worktree work: %v", err)
	}
	if workspace, err := p.Workspace("build1"); err != nil || workspace != "/srv/work" {
		t.Fatalf("a drifted host must still name its workspace, got %q, %v", workspace, err)
	}
}

func TestPlacerRefusesAnUnknownHost(t *testing.T) {
	p := placerWith(t, provisioned("build1"), "")
	_, err := p.Worktrees("nowhere")
	if notFound, ok := errors.AsType[*fleet.NotFoundError](err); !ok || notFound.Name != "nowhere" || notFound.Known != "build1" {
		t.Fatalf("an unknown host must be refused with the ones that exist, got %v", err)
	}
}

func TestPlacerRefusesAnUnpinnedHost(t *testing.T) {
	unpinned := provisioned("build1")
	unpinned.HostKey, unpinned.KnownHosts = "", ""
	p := placerWithLayout(t, unpinned, "", testRuntime(t))
	if _, err := p.Ready(t.Context(), "build1"); !errors.Is(err, fleet.ErrKeyPinMissing) {
		t.Fatalf("a host without a pinned key must be refused with ErrKeyPinMissing, got %v", err)
	}
}

func TestPlacerHoldsThePlaceItTookUntilItsSlotIsReleased(t *testing.T) {
	capped := provisioned("build1")
	capped.MaxSessions = 1
	p := placerWith(t, capped, "")
	slot, err := p.ReadyForSession(t.Context(), "build1", "demo", "app")
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.ReadyForSession(t.Context(), "build1", "late", "app")
	refusal, ok := errors.AsType[*fleet.AlternativesError](err)
	if want := (fleet.Request{Host: "build1", Session: "late", Project: "app"}); !ok || refusal.Request != want {
		t.Fatalf("the taken place must refuse the next session with offers for it, got %v", err)
	}
	slot.Release()
	if _, err := p.Ready(t.Context(), "build1"); err != nil {
		t.Fatalf("a released place must be free again, got %v", err)
	}
}
