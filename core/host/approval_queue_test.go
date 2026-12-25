package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

func TestTwoAskRuledCallsWaitForTheOperatorTogether(t *testing.T) {
	desk, approvalTab, _ := newTestDesk(t)
	addSessionInMode(t, desk.store, "asking", approval.ModeAsk)
	declareRuledDocs(t, desk.store, map[string]mcp.ToolRule{"search": mcp.ToolAsk, "write_file": mcp.ToolAsk})
	first := decideInBackground(desk.Broker, "asking", "mcp__docs__search")
	second := decideInBackground(desk.Broker, "asking", "mcp__docs__write_file")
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
