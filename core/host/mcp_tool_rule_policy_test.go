package host

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestMCPToolPolicyTurnsEachRuleIntoItsDecision(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	addDocsServer(t, cmds)
	for tool, rule := range map[string]string{"write_file": "never", "search": "ask", "read_file": "auto"} {
		if _, err := runMCP(t, cmds, verbMCPRule, map[string]string{paramName: "docs", paramMCPTool: tool, paramMCPRule: rule}); err != nil {
			t.Fatal(err)
		}
	}
	policy := mcpToolPolicy(store)
	want := map[string]approval.Decision{
		"write_file": approval.Deny,
		"search":     approval.Ask,
		"read_file":  approval.Allow,
	}
	for tool, decision := range want {
		got, matched := policy.Decide(approval.Request{Tool: "mcp__docs__" + tool})
		if !matched || got != decision {
			t.Fatalf("%s: decision = %v (matched %v), want %v", tool, got, matched, decision)
		}
	}
	if _, matched := policy.Decide(approval.Request{Tool: "mcp__docs__other"}); matched {
		t.Fatal("a tool without a rule must not match any rule")
	}
}

func TestMCPToolRulesReachSessionsWithoutAgent(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	addDocsServer(t, cmds)
	if _, err := runMCP(t, cmds, verbMCPRule, map[string]string{paramName: "docs", paramMCPTool: "write_file", paramMCPRule: "never"}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "plain", ChannelID: "c1", Approvals: "strict"}, nil); err != nil {
		t.Fatal(err)
	}
	pol, _ := sessionPolicy(clitext.NewMessages(), testLanguage(), io.Discard, store, nil, "plain")
	if d, _ := pol.Decide(approval.Request{Tool: "mcp__docs__write_file"}); d != approval.Deny {
		t.Fatalf("decision = %v, want deny for a session without agent", d)
	}
}

func TestMCPToolRuleDecidesBeforeAnyPrompt(t *testing.T) {
	desk, _, _ := newTestDesk(t)
	if err := desk.store.AddMCPServers([]mcp.Record{{Name: "docs", Transport: "stdio", Command: "docs-mcp"}}); err != nil {
		t.Fatal(err)
	}
	for tool, rule := range map[string]mcp.ToolRule{"write_file": mcp.ToolNever, "read_file": mcp.ToolAuto} {
		if _, err := desk.store.SetMCPToolRule("docs", tool, rule); err != nil {
			t.Fatal(err)
		}
	}
	for tool, want := range map[string]approval.Decision{"write_file": approval.Deny, "read_file": approval.Allow} {
		decided := make(chan approval.Decision, 1)
		go func() {
			decision, _ := desk.decideWithin(context.Background(), 30*time.Second, "s1", approval.Request{Tool: "mcp__docs__" + tool})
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
