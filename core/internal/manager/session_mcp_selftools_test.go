package manager

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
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
			addRefreshSession(t, st, state.Session{Person: authz.LocalPersonID, Name: "s1", Agent: tc.agent, Vendor: "banyan", Worktree: wt})
			if err := h.RefreshMCP(t.Context(), "s1"); err != nil {
				t.Fatal(err)
			}
			if served := servesSelfTools(t, wt); served == tc.off {
				t.Fatalf("the workspace serves %s = %v with the switch off = %v", agent.SelfToolsServer, served, tc.off)
			}
		})
	}
}

func TestRefreshMCPPreparesASessionWithoutVendorForTheBackendItsCommandLaunches(t *testing.T) {
	t.Setenv("HERRSCHER_BACKEND", "")
	for _, agentName := range []string{"", "roblox"} {
		h, st := refreshHandler(t)
		h.agents = noBackendStore(t)
		h.resolveVendor = func(vendor, _, cmd string) (string, error) {
			if vendor == "" && cmd == "banyan" {
				return "banyan", nil
			}
			return vendor, nil
		}
		wt := t.TempDir()
		addRefreshSession(t, st, state.Session{Person: authz.LocalPersonID, Name: "s1", Agent: agentName, Cmd: "banyan", Worktree: wt})
		if err := h.RefreshMCP(t.Context(), "s1"); err != nil {
			t.Fatalf("agent %q: RefreshMCP of a session without vendor = %v", agentName, err)
		}
		if !servesSelfTools(t, wt) {
			t.Fatalf("agent %q: the workspace of a session without vendor misses %s", agentName, agent.SelfToolsServer)
		}
	}
}

func noBackendStore(t *testing.T) *agent.Store {
	t.Helper()
	store := agent.NewStore(t.TempDir())
	if _, err := store.Create(agent.CreateSpec{Name: "roblox", Soul: "PERSONA"}); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestProvisionAgentWithoutBackendPreparesTheWorkspaceOfTheBackendItLaunches(t *testing.T) {
	t.Setenv("HERRSCHER_BACKEND", "")
	h, wt := profiledSessionHandler(t, "")
	h.agents = noBackendStore(t)
	h.resolveVendor = func(vendor, _, _ string) (string, error) {
		if vendor == "" {
			return "banyan", nil
		}
		return vendor, nil
	}
	dir, _, err := provisionChild(t, h, wt, "")
	if err != nil {
		t.Fatalf("provision an agent without backend: %v", err)
	}
	if !servesSelfTools(t, dir) {
		t.Fatalf("the workspace of an agent without backend misses %s", agent.SelfToolsServer)
	}
}
