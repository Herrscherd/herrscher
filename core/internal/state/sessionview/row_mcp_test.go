package sessionview_test

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/selftools"
)

type fakeWaits map[string]string

func (f fakeWaits) WaitingFor(name string) (string, bool) {
	server, waiting := f[name]
	return server, waiting
}

func registerDocsAndPost(t *testing.T, store *state.State) {
	t.Helper()
	if err := store.AddMCPServers([]mcp.Record{
		{Name: "docs", Transport: "stdio", Command: "docs-mcp", Status: mcp.StatusPending},
		{Name: "post", Transport: "stdio", Command: "post-mcp", Status: mcp.StatusPending},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestTheMCPServersOfASessionFollowItsAgent(t *testing.T) {
	r := newRig(t, state.Session{Name: "one", Agent: "builder"})
	registerDocsAndPost(t, r.store)
	if err := r.store.SetMCPAgentUse("builder", "post", true); err != nil {
		t.Fatal(err)
	}
	if err := r.store.SetMCPAgentUse("builder", "docs", true); err != nil {
		t.Fatal(err)
	}
	row := r.row(t, "one")
	if row.MCP == nil || !slices.Equal(row.MCP.Servers, []string{"docs", "post"}) {
		t.Fatalf("servers = %+v, want docs and post sorted", row.MCP)
	}
	if len(row.MCP.Off) != 0 || row.MCP.Wanted != nil {
		t.Fatalf("off = %v wanted = %v, want none", row.MCP.Off, row.MCP.Wanted)
	}
	listed := r.listed(t)
	mcpJSON, ok := listed[0]["mcp"].(map[string]any)
	if !ok {
		t.Fatalf("mcp in JSON = %v, want an object", listed[0]["mcp"])
	}
	if off, ok := mcpJSON["off"].([]any); !ok || len(off) != 0 {
		t.Fatalf("mcp.off in JSON = %v, want an empty array", mcpJSON["off"])
	}
}

func TestASessionWithoutAgentInheritsItsParentsServers(t *testing.T) {
	r := newRig(
		t,
		state.Session{Name: "parent", Agent: "builder"},
		state.Session{Name: "child", Parent: "parent"},
	)
	registerDocsAndPost(t, r.store)
	if err := r.store.SetMCPAgentUse("builder", "docs", true); err != nil {
		t.Fatal(err)
	}
	if got := r.row(t, "child").MCP.Servers; !slices.Equal(got, []string{"docs"}) {
		t.Fatalf("child servers = %v, want the parent's docs", got)
	}
}

func TestACutServerStaysInServersAndIsListedAsOff(t *testing.T) {
	r := newRig(t, state.Session{Name: "one", Agent: "builder", MCPOff: []string{"docs"}})
	registerDocsAndPost(t, r.store)
	if err := r.store.SetMCPAgentUse("builder", "docs", true); err != nil {
		t.Fatal(err)
	}
	row := r.row(t, "one")
	if !slices.Equal(row.MCP.Servers, []string{"docs"}) || !slices.Equal(row.MCP.Off, []string{"docs"}) {
		t.Fatalf("servers = %v off = %v, want docs in both", row.MCP.Servers, row.MCP.Off)
	}
}

func TestACutOfHerrscherIsOnlyListedAsOff(t *testing.T) {
	r := newRig(t, state.Session{Name: "one", Agent: "builder", MCPOff: []string{selftools.ServerName}})
	registerDocsAndPost(t, r.store)
	row := r.row(t, "one")
	if slices.Contains(row.MCP.Servers, selftools.ServerName) {
		t.Fatalf("servers = %v, want herrscher only in off", row.MCP.Servers)
	}
	if !slices.Equal(row.MCP.Off, []string{selftools.ServerName}) {
		t.Fatalf("off = %v, want herrscher", row.MCP.Off)
	}
}

func TestAHeldTurnShowsTheServerItWaitsForUntilItIsReleased(t *testing.T) {
	r := newRig(t, state.Session{Name: "one", Agent: "builder"})
	registerDocsAndPost(t, r.store)
	waits := fakeWaits{"one": "docs"}
	r.waits = waits
	if got := r.row(t, "one").MCP.Wanted; got == nil || got.Server != "docs" {
		t.Fatalf("wanted = %+v, want docs while the turn is held", got)
	}
	delete(waits, "one")
	if got := r.row(t, "one").MCP.Wanted; got != nil {
		t.Fatalf("wanted = %+v after the release, want none", got)
	}
}

func TestWithoutAWaitSourceWantedIsOmitted(t *testing.T) {
	r := newRig(t, state.Session{Name: "one", Agent: "builder"})
	registerDocsAndPost(t, r.store)
	if got := r.row(t, "one").MCP.Wanted; got != nil {
		t.Fatalf("wanted = %+v with no wait source, want none", got)
	}
}
