package host

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func addSessionInMode(t *testing.T, store *state.State, name string, mode approval.Mode) {
	t.Helper()
	if err := store.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: name, ChannelID: name + "-channel", Approvals: mode.String()}, nil); err != nil {
		t.Fatal(err)
	}
}

func decideInBackground(desk *approvalDesk, session, tool string) <-chan approval.Decision {
	return decideRequestInBackground(desk, session, approval.Request{Tool: tool})
}

func decideRequestInBackground(desk *approvalDesk, session string, req approval.Request) <-chan approval.Decision {
	decided := make(chan approval.Decision, 1)
	go func() {
		decision, _ := desk.decideWithin(context.Background(), 30*time.Second, session, req)
		decided <- decision
	}()
	return decided
}

func TestMCPNeverRuleHoldsInBypassWithoutAPrompt(t *testing.T) {
	desk, approvalTab, _ := newTestDesk(t)
	addSessionInMode(t, desk.store, "bypassed", approval.ModeBypass)
	if err := desk.store.AddMCPServers([]mcp.Record{{Name: "docs", Transport: "stdio", Command: "docs-mcp"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.store.SetMCPToolRule("docs", "write_file", mcp.ToolNever); err != nil {
		t.Fatal(err)
	}
	decided := decideInBackground(desk, "bypassed", "mcp__docs__write_file")
	select {
	case decision := <-decided:
		if decision != approval.Deny {
			t.Fatalf("decision = %v, want deny: a never rule holds in bypass", decision)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the never rule went to the operator in bypass instead of being enforced")
	}
	if n := len(pendingApprovals(approvalTab, nil)); n != 0 {
		t.Fatalf("%d approvals pending, want none", n)
	}
}

func TestSmartAskRuledToolIsNotJudged(t *testing.T) {
	desk, approvalTab, _ := newTestDesk(t)
	var judged atomic.Int32
	approvalTab.judge = func(context.Context, approval.Request) (approval.Risk, error) {
		judged.Add(1)
		return approval.RiskLow, nil
	}
	addSessionInMode(t, desk.store, "smart", approval.ModeSmart)
	if err := desk.store.AddMCPServers([]mcp.Record{{Name: "docs", Transport: "stdio", Command: "docs-mcp"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.store.SetMCPToolRule("docs", "search", mcp.ToolAsk); err != nil {
		t.Fatal(err)
	}
	decided := decideInBackground(desk, "smart", "mcp__docs__search")
	pending := awaitPendingLive(t, approvalTab, 1)
	if !answerApproval(approvalTab, pending[0].ID, approval.Allow) {
		t.Fatal("the question vanished before the operator answered")
	}
	if decision := <-decided; decision != approval.Allow {
		t.Fatalf("decision = %v, want the operator's allow", decision)
	}
	if n := judged.Load(); n != 0 {
		t.Fatalf("the judge rated an ask-ruled tool %d times, want 0", n)
	}
}

func TestAskRuleGoesToTheOperatorInAskMode(t *testing.T) {
	for _, answer := range []approval.Decision{approval.Allow, approval.Deny} {
		t.Run(answer.String(), func(t *testing.T) {
			desk, approvalTab, _ := newTestDesk(t)
			addSessionInMode(t, desk.store, "asking", approval.ModeAsk)
			if err := desk.store.AddMCPServers([]mcp.Record{{Name: "docs", Transport: "stdio", Command: "docs-mcp"}}); err != nil {
				t.Fatal(err)
			}
			if _, err := desk.store.SetMCPToolRule("docs", "search", mcp.ToolAsk); err != nil {
				t.Fatal(err)
			}
			decided := decideInBackground(desk, "asking", "mcp__docs__search")
			pending := awaitPendingLive(t, approvalTab, 1)
			if !answerApproval(approvalTab, pending[0].ID, answer) {
				t.Fatal("the question vanished before the operator answered")
			}
			if decision := <-decided; decision != answer {
				t.Fatalf("decision = %v, want the operator's %v", decision, answer)
			}
		})
	}
}
