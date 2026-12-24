package host

import (
	"context"
	"errors"
	"io"
	"testing"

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

func placerWith(t *testing.T, h fleet.Host, sourceVersion string) hostPlacer {
	t.Helper()
	return placerWithLayout(t, pinnedForTest(h), sourceVersion, testRuntime(t))
}

func placerWithLayout(t *testing.T, h fleet.Host, sourceVersion string, layout RuntimeLayout) hostPlacer {
	t.Helper()
	st := state.NewState(t.TempDir() + "/s.json")
	if err := st.AddHost(h); err != nil {
		t.Fatal(err)
	}
	p := newHostPlacer(clitext.NewMessages(), testLanguage(), io.Discard, st, layout, runner.NewSSHVersion(), "inst", nil, func() string { return sourceVersion }, agent.Workspaces{})
	p.binaryVerifier = acceptBinary
	return p
}

func productionPlacerWithLayout(t *testing.T, h fleet.Host, layout RuntimeLayout) hostPlacer {
	t.Helper()
	st := state.NewState(t.TempDir() + "/s.json")
	if err := st.AddHost(h); err != nil {
		t.Fatal(err)
	}
	return newHostPlacer(clitext.NewMessages(), testLanguage(), io.Discard, st, layout, runner.NewSSHVersion(), "inst", nil, func() string { return "" }, agent.Workspaces{})
}

func acceptBinary(context.Context, runner.SSH, string, string) error {
	return nil
}

func TestPlacerLocalNeedsNoRecord(t *testing.T) {
	p := placerWith(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher"}, "")
	ws, err := p.Workspace("")
	if err != nil {
		t.Fatal(err)
	}
	if ws != p.st.WorkspaceRoot() {
		t.Fatalf("the empty host must be this machine, got %q", ws)
	}
}

func TestPlacerRefusesAnUnprovisionedHost(t *testing.T) {
	p := placerWith(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work"}, "")
	_, err := p.Workspace("build1")
	var notProvisioned *hostNotProvisionedError
	if !errors.As(err, &notProvisioned) || notProvisioned.Name != "build1" {
		t.Fatalf("a host with no binary must be refused as not provisioned, got %v", err)
	}
}

func TestPlacerRefusesAVersionDrift(t *testing.T) {
	p := placerWith(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher", Version: "abc1234"}, "def5678")
	_, err := p.Ready(t.Context(), "build1")
	var drift *hostVersionMismatchError
	if !errors.As(err, &drift) {
		t.Fatalf("a host running another build must refuse as a version mismatch, got %v", err)
	}
	if drift.Have != "abc1234" || drift.Want != "def5678" {
		t.Fatalf("the refusal must carry both builds, got have %q want %q", drift.Have, drift.Want)
	}
	if _, err := p.Worktrees("build1"); err != nil {
		t.Fatalf("a drifted host must still answer worktree work: %v", err)
	}
	if _, err := p.Workspace("build1"); err != nil {
		t.Fatalf("a drifted host must still name its workspace: %v", err)
	}
}

func TestPlacerReadyRefusesAnUnprovisionedHost(t *testing.T) {
	p := placerWith(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work"}, "")
	var notProvisioned *hostNotProvisionedError
	if _, err := p.Ready(t.Context(), "build1"); !errors.As(err, &notProvisioned) {
		t.Fatalf("a host with no binary must be refused as not provisioned, got %v", err)
	}
	if _, err := p.Ready(t.Context(), ""); err != nil {
		t.Fatalf("this machine is always ready, got %v", err)
	}
}

func TestPlacerAcceptsWhenTheSourceVersionIsUnknown(t *testing.T) {
	p := placerWith(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher", Version: "abc1234"}, "")
	if _, err := p.Ready(t.Context(), "build1"); err != nil {
		t.Fatalf("nothing to compare against is not a drift, got %v", err)
	}
	ws, err := p.Workspace("build1")
	if err != nil {
		t.Fatal(err)
	}
	if ws != "/srv/work" {
		t.Fatalf("workspace must come from the host record, got %q", ws)
	}
}

func TestPlacerRefusesAnUnknownHost(t *testing.T) {
	p := placerWith(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher"}, "")
	_, err := p.Worktrees("nowhere")
	var notFound *hostNotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("an unknown host must be refused as not found, got %v", err)
	}
	if notFound.Name != "nowhere" {
		t.Fatalf("the refusal must name the host asked for, got %q", notFound.Name)
	}
	if notFound.Known != "build1" {
		t.Fatalf("the refusal must name what does exist, got known %q", notFound.Known)
	}
}

func TestPlacerEnsureProjectIgnoresLocal(t *testing.T) {
	p := placerWith(t, fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher"}, "")
	if err := p.EnsureProject(t.Context(), "", "app", "/w/app"); err != nil {
		t.Fatalf("the daemon's own workspace needs no clone, got %v", err)
	}
	if err := p.EnsureProject(t.Context(), "build1", "", "/srv/work"); err != nil {
		t.Fatalf("a session with no project has nothing to clone, got %v", err)
	}
}
