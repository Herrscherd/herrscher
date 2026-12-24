package mcpregistry

import (
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func scopedRegistry(t *testing.T) *state.State {
	t.Helper()
	keyring.MockInit()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddMCPServers([]mcp.Record{
		{Name: "alpha", Transport: "stdio", Command: "alpha-mcp", Status: mcp.StatusPending},
		{Name: "beta", Transport: "stdio", Command: "beta-mcp", Status: mcp.StatusPending},
	}); err != nil {
		t.Fatal(err)
	}
	return store
}

func unusedByName(t *testing.T, store *state.State, scope Scope) map[string]bool {
	t.Helper()
	servers, err := NewCatalog(store, NewKeeper(t.TempDir())).Servers(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	unused := make(map[string]bool, len(servers))
	for idx := range servers {
		unused[servers[idx].Name] = servers[idx].Unused
	}
	return unused
}

func TestServersKeepOnlyTheAgentSet(t *testing.T) {
	store := scopedRegistry(t)
	if err := store.SetMCPAgentUse("worker", "alpha", true); err != nil {
		t.Fatal(err)
	}
	unused := unusedByName(t, store, Scope{Agent: "worker"})
	if unused["alpha"] || !unused["beta"] {
		t.Fatalf("unused = %v, want alpha kept and beta unused", unused)
	}
}

func TestServersFollowTheScopeOfTheSession(t *testing.T) {
	store := scopedRegistry(t)
	if err := store.SetMCPAgentUse("worker", "beta", true); err != nil {
		t.Fatal(err)
	}
	servers, err := NewCatalog(store, NewKeeper(t.TempDir())).Servers(t.Context(), Scope{Agent: "worker"})
	if err != nil {
		t.Fatal(err)
	}
	for idx := range servers {
		if servers[idx].Unused != (servers[idx].Name == "alpha") {
			t.Fatalf("server %s unused = %t, want the agent set of worker to decide", servers[idx].Name, servers[idx].Unused)
		}
	}
}

func TestSubAgentServersInheritTheParentSet(t *testing.T) {
	store := scopedRegistry(t)
	if err := store.SetMCPAgentUse("worker", "alpha", true); err != nil {
		t.Fatal(err)
	}
	if err := store.AddSessionInSlot(state.Session{Name: "parent", Agent: "worker"}, nil); err != nil {
		t.Fatal(err)
	}
	unused := unusedByName(t, store, Scope{Agent: "sub", Parent: "parent"})
	if unused["alpha"] || !unused["beta"] {
		t.Fatalf("unused = %v, want the parent set to reach the sub-agent", unused)
	}
}

func TestSessionCutMarksTheServerUnusedForThatSessionOnly(t *testing.T) {
	store := scopedRegistry(t)
	if err := store.SetMCPAgentUse("worker", "alpha", true); err != nil {
		t.Fatal(err)
	}
	if err := store.SetMCPAgentUse("worker", "beta", true); err != nil {
		t.Fatal(err)
	}
	if err := store.AddSessionInSlot(state.Session{Name: "cut", Agent: "worker"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.SetSessionMCPCut("cut", "alpha", true); err != nil {
		t.Fatal(err)
	}
	cut := unusedByName(t, store, Scope{Agent: "worker", Session: "cut"})
	if !cut["alpha"] || cut["beta"] {
		t.Fatalf("unused in cut session = %v, want alpha cut and beta kept", cut)
	}
	other := unusedByName(t, store, Scope{Agent: "worker"})
	if other["alpha"] {
		t.Fatalf("unused in another session = %v, want alpha kept", other)
	}
}

func TestSessionWithoutAgentUsesTheDefaultSet(t *testing.T) {
	store := scopedRegistry(t)
	if err := store.SetMCPDefaultUse("beta", true); err != nil {
		t.Fatal(err)
	}
	unused := unusedByName(t, store, Scope{})
	if !unused["alpha"] || unused["beta"] {
		t.Fatalf("unused = %v, want the default set beta kept and alpha unused", unused)
	}
}
