package mcpregistry

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

func TestRecordedGivesTheServersOfServersWithoutCallingAnyOfThem(t *testing.T) {
	provider := newProbeProvider(t, func(*probeProvider, string) {})
	store, keeper := probeRegistry(t, provider)
	recorded, err := NewCatalog(store, keeper).Recorded(t.Context(), Scope{})
	if err != nil {
		t.Fatal(err)
	}
	if called := len(provider.entered); called != 0 {
		t.Fatalf("Recorded called the servers %d times, want none", called)
	}
	if served := serversWithin(t, store, keeper); !slices.Equal(namesOfServers(recorded), namesOfServers(served)) {
		t.Fatalf("recorded = %v, served = %v, want the same servers", namesOfServers(recorded), namesOfServers(served))
	}
}

func TestRecordedLeavesOutAnOAuthServerThatCannotSignInAndMarksNothing(t *testing.T) {
	store, keeper := probeRegistry(t, newProbeProvider(t, func(*probeProvider, string) {}))
	if err := markSignInNeeded(store, "s0"); err != nil {
		t.Fatal(err)
	}
	if err := markUnavailable(store, "s1"); err != nil {
		t.Fatal(err)
	}
	if err := keeper.ForgetTokens(t.Context(), "s2"); err != nil {
		t.Fatal(err)
	}
	before := store.SnapshotMCPServers()
	recorded, err := NewCatalog(store, keeper).Recorded(t.Context(), Scope{})
	if err != nil {
		t.Fatal(err)
	}
	names := namesOfServers(recorded)
	if len(names) != probedServers-3 || slices.Contains(names, "s0") || slices.Contains(names, "s1") || slices.Contains(names, "s2") {
		t.Fatalf("recorded = %v, want every server but s0, s1 and s2", names)
	}
	after := store.SnapshotMCPServers()
	for idx := range before {
		if before[idx].Status != after[idx].Status || before[idx].Cause != after[idx].Cause {
			t.Fatalf("Recorded marked %s", before[idx].Name)
		}
	}
}

func namesOfServers(servers []mcp.Server) []string {
	names := make([]string, 0, len(servers))
	for idx := range servers {
		names = append(names, servers[idx].Name)
	}
	return names
}
