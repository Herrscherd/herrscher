package provision_test

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/foldertest"
)

func TestRefreshHonoursTheSessionCutOfHerrscher(t *testing.T) {
	for _, agentName := range []string{"", "roblox"} {
		t.Run("agent "+agentName, func(t *testing.T) {
			bench := newBench(t, "")
			wt := t.TempDir()
			bench.add(t, state.Session{Name: "s1", Agent: agentName, Vendor: "banyan", Worktree: wt})
			if err := bench.store.SetSessionMCPCut("s1", agent.SelfToolsServer, true); err != nil {
				t.Fatal(err)
			}
			if err := bench.desk().Refresh(t.Context(), "s1"); err != nil {
				t.Fatal(err)
			}
			if foldertest.ServesSelfTools(t, wt) {
				t.Fatalf("the cut session still serves %s", agent.SelfToolsServer)
			}
		})
	}
}

func TestChangingTheSessionCutOfHerrscherRegeneratesTheWorkspace(t *testing.T) {
	bench := newBench(t, "")
	wt := t.TempDir()
	bench.add(t, state.Session{Name: "s1", Agent: "roblox", Vendor: "banyan", Worktree: wt})
	if err := bench.desk().Refresh(t.Context(), "s1"); err != nil {
		t.Fatal(err)
	}
	if !foldertest.ServesSelfTools(t, wt) {
		t.Fatalf("the fresh session does not serve %s", agent.SelfToolsServer)
	}
	if err := bench.desk().ChangeMCPUse(t.Context(), func() error {
		return bench.store.SetSessionMCPCut("s1", agent.SelfToolsServer, true)
	}); err != nil {
		t.Fatal(err)
	}
	if foldertest.ServesSelfTools(t, wt) {
		t.Fatalf("after the cut the workspace still serves %s", agent.SelfToolsServer)
	}
	if err := bench.desk().ChangeMCPUse(t.Context(), func() error {
		return bench.store.SetSessionMCPCut("s1", agent.SelfToolsServer, false)
	}); err != nil {
		t.Fatal(err)
	}
	if !foldertest.ServesSelfTools(t, wt) {
		t.Fatalf("after the lift the workspace misses %s", agent.SelfToolsServer)
	}
}

func TestTheCutOfHerrscherLeavesOtherSessionsAlone(t *testing.T) {
	bench := newBench(t, "")
	cutWt, otherWt := t.TempDir(), t.TempDir()
	bench.add(t, state.Session{Name: "cut", Agent: "roblox", Vendor: "banyan", Worktree: cutWt})
	bench.add(t, state.Session{Name: "other", Agent: "roblox", Vendor: "banyan", Worktree: otherWt})
	if err := bench.store.SetSessionMCPCut("cut", agent.SelfToolsServer, true); err != nil {
		t.Fatal(err)
	}
	if err := bench.desk().Refresh(t.Context(), "other"); err != nil {
		t.Fatal(err)
	}
	if !foldertest.ServesSelfTools(t, otherWt) {
		t.Fatalf("a session without the cut lost %s", agent.SelfToolsServer)
	}
}
