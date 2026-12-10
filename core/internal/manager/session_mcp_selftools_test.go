package manager

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func servesSelfTools(t *testing.T, dir string) bool {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, backendfixture.WorkspaceFile))
	if err != nil {
		t.Fatal(err)
	}
	var document backendfixture.Workspace
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	return slices.ContainsFunc(document.Servers, func(server backendfixture.WorkspaceServer) bool {
		return server.Name == agent.SelfToolsServer
	})
}

func TestRefreshMCPFollowsTheSelfToolsSwitchTheHandlerWasGiven(t *testing.T) {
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
			h, st := refreshHandler(t)
			h.SetWorkspaces(agent.Workspaces{SelfToolsOff: tc.off})
			wt := t.TempDir()
			addRefreshSession(t, st, state.Session{Name: "s1", Agent: tc.agent, Vendor: "claude", Worktree: wt})
			if err := h.RefreshMCP(t.Context(), "s1"); err != nil {
				t.Fatal(err)
			}
			if served := servesSelfTools(t, wt); served == tc.off {
				t.Fatalf("the workspace serves %s = %v with the switch off = %v", agent.SelfToolsServer, served, tc.off)
			}
		})
	}
}
