package hostview_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

const testInstance = "inst"

func provisioned(name string) fleet.Host {
	return fleet.Host{
		AllProjects: true, Name: name, SSH: "me@" + name, Workspace: "/srv/work", Bin: "/srv/bin/herrscher",
		HostKey: "SHA256:0123456789abcdefghijklmnopqrstuvwxyzABCDEFG", KnownHosts: "/nowhere/known_hosts",
	}
}

func storeWith(t *testing.T, hosts ...fleet.Host) *state.State {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for index := range hosts {
		if err := store.AddHost(hosts[index]); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func placerOn(t *testing.T, host fleet.Host, sourceVersion string) hostview.Placer {
	t.Helper()
	return placerOver(t, storeWith(t, host), sourceVersion)
}

func placerOver(t *testing.T, store *state.State, sourceVersion string) hostview.Placer {
	t.Helper()
	dialer := fleet.Dialer{Layout: runtimetest.Layout(t), SSHVersion: runner.NewSSHVersion(), Unshared: func(string, error) {}}
	return hostview.Placer{
		Store: store,
		Placement: fleet.NewPlacement(fleet.PlacementNeeds{
			Hosts:     store,
			Connect:   dialer.SSH,
			Verify:    func(context.Context, runner.SSH, string, string) error { return nil },
			Version:   func() string { return sourceVersion },
			LocalCopy: hostview.LocalCopyIn(store),
			WaitLimit: time.Minute,
			Poll:      time.Millisecond,
		}),
		Local: worktree.NewWorktreer(nil, testInstance),
		Remote: func(transport runner.SSH, bin string) *worktree.Remote {
			return worktree.NewRemote(nil, transport, bin, testInstance)
		},
	}
}

func TestPlacerTakesTheEmptyHostForThisMachine(t *testing.T) {
	p := placerOn(t, provisioned("build1"), "")
	workspace, err := p.Workspace("")
	if err != nil || workspace != p.Store.WorkspaceRoot() {
		t.Fatalf("workspace of this machine = %q, %v, want %q", workspace, err, p.Store.WorkspaceRoot())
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
	p := placerOn(t, drifted, "def5678")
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
	p := placerOn(t, provisioned("build1"), "")
	_, err := p.Worktrees("nowhere")
	if notFound, ok := errors.AsType[*fleet.NotFoundError](err); !ok || notFound.Name != "nowhere" || notFound.Known != "build1" {
		t.Fatalf("an unknown host must be refused with the ones that exist, got %v", err)
	}
}

func TestPlacerRefusesAnUnpinnedHost(t *testing.T) {
	unpinned := provisioned("build1")
	unpinned.HostKey, unpinned.KnownHosts = "", ""
	p := placerOn(t, unpinned, "")
	if _, err := p.Ready(t.Context(), "build1"); !errors.Is(err, fleet.ErrKeyPinMissing) {
		t.Fatalf("a host without a pinned key must be refused with ErrKeyPinMissing, got %v", err)
	}
}

func TestPlacerHoldsThePlaceItTookUntilItsSlotIsReleased(t *testing.T) {
	capped := provisioned("build1")
	capped.MaxSessions = 1
	p := placerOn(t, capped, "")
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
