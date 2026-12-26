package provision_test

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/foldertest"
)

func TestRefreshFollowsTheSelfToolsSwitchTheDeskWasGiven(t *testing.T) {
	for _, tc := range []struct {
		name  string
		agent string
		off   bool
	}{
		{"agent session, switch off", "roblox", true},
		{"agent session, switch on", "roblox", false},
		{"session without agent, switch off", "", true},
		{"session without agent, switch on", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bench := newBench(t, "")
			bench.needs.Workspaces = agent.Workspaces{SelfToolsOff: tc.off}
			wt := t.TempDir()
			bench.add(t, state.Session{Name: "s1", Agent: tc.agent, Vendor: "banyan", Worktree: wt})
			if err := bench.desk().Refresh(t.Context(), "s1"); err != nil {
				t.Fatal(err)
			}
			if served := foldertest.ServesSelfTools(t, wt); served == tc.off {
				t.Fatalf("the workspace serves %s = %v with the switch off = %v", agent.SelfToolsServer, served, tc.off)
			}
		})
	}
}

func TestRefreshPreparesASessionWithoutVendorForTheBackendItsCommandLaunches(t *testing.T) {
	for _, agentName := range []string{"", "roblox"} {
		bench := newBench(t, "")
		bench.needs.Agents = foldertest.Agents(t, agent.CreateSpec{Name: "roblox", Soul: "PERSONA"}, "")
		bench.world.Profiles = nil
		bench.world.Commands = map[string]string{"banyan": "banyan"}
		wt := t.TempDir()
		bench.add(t, state.Session{Name: "s1", Agent: agentName, Cmd: "banyan", Worktree: wt})
		if err := bench.desk().Refresh(t.Context(), "s1"); err != nil {
			t.Fatalf("agent %q: Refresh of a session without vendor = %v", agentName, err)
		}
		if !foldertest.ServesSelfTools(t, wt) {
			t.Fatalf("agent %q: the workspace of a session without vendor misses %s", agentName, agent.SelfToolsServer)
		}
	}
}
