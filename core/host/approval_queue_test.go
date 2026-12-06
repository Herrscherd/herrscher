package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestTwoAskRuledCallsWaitForTheOperatorTogether(t *testing.T) {
	desk, approvalTab, _ := newTestDesk(t)
	addSessionInMode(t, desk.store, "asking", approval.ModeAsk)
	if err := desk.store.AddMCPServers([]state.MCPServer{{Name: "docs", Transport: "stdio", Command: "docs-mcp"}}); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"search", "write_file"} {
		if _, err := desk.store.SetMCPToolRule("docs", tool, state.MCPToolAsk); err != nil {
			t.Fatal(err)
		}
	}
	first := decideInBackground(desk, "asking", "mcp__docs__search")
	second := decideInBackground(desk, "asking", "mcp__docs__write_file")
	for _, pending := range awaitPendingLive(t, approvalTab, 2) {
		if !answerApproval(approvalTab, pending.ID, approval.Allow) {
			t.Fatal("a question vanished before the operator answered")
		}
	}
	for _, decided := range []<-chan approval.Decision{first, second} {
		if decision := <-decided; decision != approval.Allow {
			t.Fatalf("decision = %v, want the operator's allow", decision)
		}
	}
}
