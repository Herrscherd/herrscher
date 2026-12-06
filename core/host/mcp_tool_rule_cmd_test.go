package host

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func addDocsServer(t *testing.T, cmds map[string]contracts.Cmd) {
	t.Helper()
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp"}); err != nil {
		t.Fatal(err)
	}
}

func TestMCPRuleSetsAndListsTheRule(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	addDocsServer(t, cmds)
	if _, err := runMCP(t, cmds, verbMCPRule, map[string]string{paramName: "docs", paramMCPTool: "write_file", paramMCPRule: "never"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.FindMCPServer("docs"); got.ToolRules["write_file"] != state.MCPToolNever {
		t.Fatalf("rule = %v, want never", got.ToolRules)
	}
	list, err := runMCP(t, cmds, verbMCPList, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, "tool write_file: never") {
		t.Fatalf("list = %q, want the tool rule shown", list)
	}
}

func TestMCPRuleRefusesWhatItCannotRule(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	addDocsServer(t, cmds)
	cases := []map[string]string{
		{paramName: "docs", paramMCPRule: "ask"},
		{paramName: "docs", paramMCPTool: "a/b", paramMCPRule: "ask"},
		{paramName: "docs", paramMCPTool: "read_file", paramMCPRule: "always"},
		{paramName: "ghost", paramMCPTool: "read_file", paramMCPRule: "ask"},
	}
	for _, args := range cases {
		if _, err := runMCP(t, cmds, verbMCPRule, args); err == nil {
			t.Fatalf("mcp rule %v must be refused", args)
		}
	}
	if got, _ := store.FindMCPServer("docs"); len(got.ToolRules) != 0 {
		t.Fatalf("refused rules were stored: %v", got.ToolRules)
	}
}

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
		got, matched := policy.Decide(approval.Request{Tool: approval.MCPTool("docs", tool)})
		if !matched || got != decision {
			t.Fatalf("%s: decision = %v (matched %v), want %v", tool, got, matched, decision)
		}
	}
	if _, matched := policy.Decide(approval.Request{Tool: approval.MCPTool("docs", "other")}); matched {
		t.Fatal("a tool without a rule must not match any rule")
	}
}

func TestMCPToolRulesReachSessionsWithoutAgent(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	addDocsServer(t, cmds)
	if _, err := runMCP(t, cmds, verbMCPRule, map[string]string{paramName: "docs", paramMCPTool: "write_file", paramMCPRule: "never"}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddSession(state.Session{Name: "plain", ChannelID: "c1", Approvals: "strict"}); err != nil {
		t.Fatal(err)
	}
	pol, _ := sessionPolicy(newHostMessages(), testLanguage(), io.Discard, store, nil, "plain")
	if d, _ := pol.Decide(approval.Request{Tool: approval.MCPTool("docs", "write_file")}); d != approval.Deny {
		t.Fatalf("decision = %v, want deny for a session without agent", d)
	}
}

func TestMCPWeightListSumsTheSetsOfEachAgentAndTheDefault(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	addDocsServer(t, cmds)
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "mail", paramMCPCmd: "mail-mcp"}); err != nil {
		t.Fatal(err)
	}
	weights := map[string]*state.MCPWeight{
		"docs": {Tools: 3, Bytes: 100, Tokens: 25},
		"mail": {Tools: 2, Bytes: 40, Tokens: 10},
	}
	for name, weight := range weights {
		if _, err := store.UpdateMCPServer(name, func(s *state.MCPServer) { s.Weight = weight }); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SetMCPAgentUse("builder", "docs", true); err != nil {
		t.Fatal(err)
	}
	if err := store.SetMCPAgentUse("builder", "mail", true); err != nil {
		t.Fatal(err)
	}
	if err := store.SetMCPDefaultUse("docs", true); err != nil {
		t.Fatal(err)
	}
	list, err := runMCP(t, cmds, verbMCPList, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		"weight of agent builder: 5 tools, 140 bytes, 35 tokens",
		"weight of sessions without agent: 3 tools, 100 bytes, 25 tokens",
	} {
		if !strings.Contains(list, line) {
			t.Fatalf("list = %q, want the line %q", list, line)
		}
	}
}

func TestMCPWeightListCountsTheUnmeasuredServers(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	addDocsServer(t, cmds)
	if err := store.SetMCPDefaultUse("docs", true); err != nil {
		t.Fatal(err)
	}
	list, err := runMCP(t, cmds, verbMCPList, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, "1 server of the set not measured yet") {
		t.Fatalf("list = %q, want the unmeasured server counted", list)
	}
}

func TestMCPToolRuleDecidesBeforeAnyPrompt(t *testing.T) {
	desk, _, _ := newTestDesk(t)
	if err := desk.store.AddMCPServers([]state.MCPServer{{Name: "docs", Transport: "stdio", Command: "docs-mcp"}}); err != nil {
		t.Fatal(err)
	}
	for tool, rule := range map[string]state.MCPToolRule{"write_file": state.MCPToolNever, "read_file": state.MCPToolAuto} {
		if _, err := desk.store.SetMCPToolRule("docs", tool, rule); err != nil {
			t.Fatal(err)
		}
	}
	for tool, want := range map[string]approval.Decision{"write_file": approval.Deny, "read_file": approval.Allow} {
		decided := make(chan approval.Decision, 1)
		go func() {
			decision, _ := desk.decideWithin(context.Background(), 30*time.Second, "s1", approval.Request{Tool: approval.MCPTool("docs", tool)})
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
