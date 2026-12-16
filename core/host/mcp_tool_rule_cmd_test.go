package host

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/mcpweight"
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
	pol, _ := sessionPolicy(newHostMessages(), testLanguage(), io.Discard, store, nil, "plain")
	if d, _ := pol.Decide(approval.Request{Tool: "mcp__docs__write_file"}); d != approval.Deny {
		t.Fatalf("decision = %v, want deny for a session without agent", d)
	}
}

func TestMCPWeightListSumsTheSetsOfEachAgentAndTheDefault(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	addDocsServer(t, cmds)
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "post", paramMCPCmd: "post-mcp"}); err != nil {
		t.Fatal(err)
	}
	weights := map[string]*state.MCPWeight{
		"docs": {Tools: 3, Bytes: 100, Tokens: 25},
		"post": {Tools: 2, Bytes: 40, Tokens: 10},
	}
	for name, weight := range weights {
		if _, err := store.UpdateMCPServer(name, func(s *state.MCPServer) { s.Weight = weight }); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SetMCPAgentUse("builder", "docs", true); err != nil {
		t.Fatal(err)
	}
	if err := store.SetMCPAgentUse("builder", "post", true); err != nil {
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

func TestMCPWeightListLeavesOutTheDisabledServers(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	addDocsServer(t, cmds)
	if _, err := store.UpdateMCPServer("docs", func(s *state.MCPServer) {
		s.Status = state.MCPDisabled
		s.Weight = &state.MCPWeight{Tools: 3, Bytes: 100, Tokens: 25}
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetMCPDefaultUse("docs", true); err != nil {
		t.Fatal(err)
	}
	list, err := runMCP(t, cmds, verbMCPList, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(list, "weight of sessions without agent: 3 tools") {
		t.Fatalf("list = %q, a disabled server must not weigh on the default", list)
	}
	if !strings.Contains(list, "weight of sessions without agent: 0 tools, 0 bytes, 0 tokens") {
		t.Fatalf("list = %q, want the default weight left at zero", list)
	}
}

func TestMCPListShowsAnUnknownRuleWordAsItIs(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	addDocsServer(t, cmds)
	if _, err := store.UpdateMCPServer("docs", func(s *state.MCPServer) {
		s.ToolRules = map[string]state.MCPToolRule{"write_file": "alwayz"}
	}); err != nil {
		t.Fatal(err)
	}
	list, err := runMCP(t, cmds, verbMCPList, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, "tool write_file: alwayz") {
		t.Fatalf("list = %q, want the stored word shown as it is", list)
	}
	if strings.Contains(list, "tool write_file: auto") {
		t.Fatalf("list = %q, an unknown rule must not display as auto", list)
	}
}

func TestMCPRuleWarnsWhenTheToolIsNotExposed(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	addDocsServer(t, cmds)
	if _, err := store.UpdateMCPServer("docs", func(s *state.MCPServer) {
		s.Weight = &state.MCPWeight{Tools: 1, ToolNames: []string{"read_file"}}
	}); err != nil {
		t.Fatal(err)
	}
	reply, err := runMCP(t, cmds, verbMCPRule, map[string]string{paramName: "docs", paramMCPTool: "write_fiel", paramMCPRule: "never"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reply, "does not expose a tool named write_fiel") {
		t.Fatalf("reply = %q, want the undeclared tool warned", reply)
	}
	if got, _ := store.FindMCPServer("docs"); got.ToolRules["write_fiel"] != state.MCPToolNever {
		t.Fatalf("rule = %v, a warned rule is still stored", got.ToolRules)
	}
	reply, err = runMCP(t, cmds, verbMCPRule, map[string]string{paramName: "docs", paramMCPTool: "read_file", paramMCPRule: "ask"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(reply, "does not expose") {
		t.Fatalf("reply = %q, a declared tool must not be warned", reply)
	}
}

func TestMCPRuleWarnsWhenTheServerWasNeverMeasured(t *testing.T) {
	cmds, _ := mcpTestRegistry(t, fakeProbe("", false))
	addDocsServer(t, cmds)
	reply, err := runMCP(t, cmds, verbMCPRule, map[string]string{paramName: "docs", paramMCPTool: "write_file", paramMCPRule: "never"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reply, "has never been measured, so the tool name write_file could not be checked") {
		t.Fatalf("reply = %q, want the unverified tool name warned", reply)
	}
}

func TestMCPRuleDoesNotWarnUnverifiedOnceMeasured(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	addDocsServer(t, cmds)
	if _, err := store.UpdateMCPServer("docs", func(s *state.MCPServer) {
		s.Weight = &state.MCPWeight{Tools: 1, ToolNames: []string{"write_file"}}
	}); err != nil {
		t.Fatal(err)
	}
	reply, err := runMCP(t, cmds, verbMCPRule, map[string]string{paramName: "docs", paramMCPTool: "write_file", paramMCPRule: "never"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(reply, "never been measured") {
		t.Fatalf("reply = %q, a measured server must not warn the tool name unverified", reply)
	}
}

func TestMCPListSaysRulesAreUncheckedUntilMeasured(t *testing.T) {
	cmds, store := mcpTestRegistry(t, fakeProbe("", false))
	addDocsServer(t, cmds)
	if _, err := store.UpdateMCPServer("docs", func(s *state.MCPServer) {
		s.ToolRules = map[string]state.MCPToolRule{"write_file": state.MCPToolNever}
	}); err != nil {
		t.Fatal(err)
	}
	list, err := runMCP(t, cmds, verbMCPList, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, "not checked against the tools yet") {
		t.Fatalf("list = %q, want the unmeasured rules flagged", list)
	}
	if _, err = store.UpdateMCPServer("docs", func(s *state.MCPServer) {
		s.Weight = &state.MCPWeight{Tools: 1, ToolNames: []string{"write_file"}}
	}); err != nil {
		t.Fatal(err)
	}
	list, err = runMCP(t, cmds, verbMCPList, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(list, "not checked against the tools yet") {
		t.Fatalf("list = %q, measured rules must not be flagged", list)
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

func TestMCPListShowsEachDetailLine(t *testing.T) {
	setDocs := func(update func(*state.MCPServer)) func(*testing.T, *state.State) {
		return func(t *testing.T, store *state.State) {
			t.Helper()
			if _, err := store.UpdateMCPServer("docs", update); err != nil {
				t.Fatal(err)
			}
		}
	}
	cases := []struct {
		name  string
		setup func(*testing.T, *state.State)
		want  string
	}{
		{
			name:  "environment variables",
			setup: setDocs(func(s *state.MCPServer) { s.EnvKeys = []string{"API_TOKEN"} }),
			want:  "\n  environment variables: API_TOKEN",
		},
		{
			name:  "journal",
			setup: setDocs(func(s *state.MCPServer) { s.Journal = "booting" }),
			want:  "\n  journal: booting",
		},
		{
			name: "failed cause",
			setup: setDocs(func(s *state.MCPServer) {
				s.Status = state.MCPFailed
				s.Cause = string(mcpweight.CauseTimeout)
			}),
			want: "\n  failed: ",
		},
		{
			name: "agents",
			setup: func(t *testing.T, store *state.State) {
				t.Helper()
				if err := store.SetMCPAgentUse("builder", "docs", true); err != nil {
					t.Fatal(err)
				}
			},
			want: "\n  agents: builder",
		},
		{
			name: "default",
			setup: func(t *testing.T, store *state.State) {
				t.Helper()
				if err := store.SetMCPDefaultUse("docs", true); err != nil {
					t.Fatal(err)
				}
			},
			want: "\n  default: sessions without agent",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmds, store := mcpTestRegistry(t, fakeProbe("", false))
			addDocsServer(t, cmds)
			tc.setup(t, store)
			list, err := runMCP(t, cmds, verbMCPList, nil)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(list, tc.want) {
				t.Fatalf("list = %q, want the line %q", list, tc.want)
			}
		})
	}
}
