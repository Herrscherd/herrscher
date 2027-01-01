package host

import (
	"context"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func declareRuledDocs(t *testing.T, store *state.State, rules map[string]mcp.ToolRule) {
	t.Helper()
	if err := store.AddMCPServers([]mcp.Record{{Name: "docs", Transport: "stdio", Command: "docs-mcp", ToolRules: rules}}); err != nil {
		t.Fatal(err)
	}
}

func TestMCPToolRuleDecidesBeforeAnyPrompt(t *testing.T) {
	desk, _, _ := newTestDesk(t)
	declareRuledDocs(t, desk.store, map[string]mcp.ToolRule{"write_file": mcp.ToolNever, "read_file": mcp.ToolAuto})
	for tool, want := range map[string]approval.Decision{"write_file": approval.Deny, "read_file": approval.Allow} {
		decided := make(chan approval.Decision, 1)
		go func() {
			decision, _ := desk.DecideWithin(context.Background(), 30*time.Second, "s1", approval.Request{Tool: "mcp__docs__" + tool})
			decided <- decision
		}()
		select {
		case decision := <-decided:
			if decision != want {
				t.Fatalf("%s got %v, want %v", tool, decision, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s was put to the operator instead of decided by its rule", tool)
		}
	}
}
