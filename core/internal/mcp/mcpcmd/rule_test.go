package mcpcmd_test

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestMCPRuleSetsAndListsTheRule(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	desk.addDocs(t)
	if _, err := desk.run(t, "rule", args{"name": "docs", "tool": "write_file", "rule": "never"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.FindMCPServer("docs"); got.ToolRules["write_file"] != mcp.ToolNever {
		t.Fatalf("rule = %v, want never", got.ToolRules)
	}
	list, err := desk.run(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, "tool write_file: never") {
		t.Fatalf("list = %q, want the tool rule shown", list)
	}
}

func TestTheLastRuleOfAToolReplacesTheFormerAndLeavesTheOthers(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	desk.addDocs(t)
	for _, given := range []args{
		{"name": "docs", "tool": "read_file", "rule": "auto"},
		{"name": "docs", "tool": "write_file", "rule": "never"},
		{"name": "docs", "tool": "write_file", "rule": "ask"},
	} {
		if _, err := desk.run(t, "rule", given); err != nil {
			t.Fatalf("mcp rule %v: %v", given, err)
		}
	}
	got, _ := desk.store.FindMCPServer("docs")
	if len(got.ToolRules) != 2 || got.ToolRules["write_file"] != mcp.ToolAsk || got.ToolRules["read_file"] != mcp.ToolAuto {
		t.Fatalf("rules = %v, want the last rule of each tool", got.ToolRules)
	}
}

func TestMCPRuleRefusesWhatItCannotRule(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	desk.addDocs(t)
	cases := []args{
		{"name": "docs", "rule": "ask"},
		{"name": "docs", "tool": "a/b", "rule": "ask"},
		{"name": "docs", "tool": "read_file", "rule": "always"},
		{"name": "ghost", "tool": "read_file", "rule": "ask"},
	}
	for _, given := range cases {
		if _, err := desk.run(t, "rule", given); err == nil {
			t.Fatalf("mcp rule %v must be refused", given)
		}
	}
	if got, _ := store.FindMCPServer("docs"); len(got.ToolRules) != 0 {
		t.Fatalf("refused rules were stored: %v", got.ToolRules)
	}
}

func TestMCPWeightListSumsTheSetsOfEachAgentAndTheDefault(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	desk.addDocs(t)
	if _, err := desk.run(t, "add", args{"name": "post", "command": "post-mcp"}); err != nil {
		t.Fatal(err)
	}
	weights := map[string]*mcp.Weight{
		"docs": {Tools: 3, Bytes: 100, Tokens: 25},
		"post": {Tools: 2, Bytes: 40, Tokens: 10},
	}
	for name, weight := range weights {
		if _, err := store.UpdateMCPServer(name, func(s *mcp.Record) { s.Weight = weight }); err != nil {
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
	list, err := desk.run(t, "list", nil)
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
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	desk.addDocs(t)
	if err := store.SetMCPDefaultUse("docs", true); err != nil {
		t.Fatal(err)
	}
	list, err := desk.run(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, "1 server of the set not measured yet") {
		t.Fatalf("list = %q, want the unmeasured server counted", list)
	}
}

func TestMCPWeightListLeavesOutTheDisabledServers(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	desk.addDocs(t)
	if _, err := store.UpdateMCPServer("docs", func(s *mcp.Record) {
		s.Status = mcp.StatusDisabled
		s.Weight = &mcp.Weight{Tools: 3, Bytes: 100, Tokens: 25}
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetMCPDefaultUse("docs", true); err != nil {
		t.Fatal(err)
	}
	list, err := desk.run(t, "list", nil)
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
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	desk.addDocs(t)
	if _, err := store.UpdateMCPServer("docs", func(s *mcp.Record) {
		s.ToolRules = map[string]mcp.ToolRule{"write_file": "alwayz"}
	}); err != nil {
		t.Fatal(err)
	}
	list, err := desk.run(t, "list", nil)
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
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	desk.addDocs(t)
	if _, err := store.UpdateMCPServer("docs", func(s *mcp.Record) {
		s.Weight = &mcp.Weight{Tools: 1}
		s.Tools = []mcp.ToolInfo{{Name: "read_file"}}
	}); err != nil {
		t.Fatal(err)
	}
	reply, err := desk.run(t, "rule", args{"name": "docs", "tool": "write_fiel", "rule": "never"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reply, "does not expose a tool named write_fiel") {
		t.Fatalf("reply = %q, want the undeclared tool warned", reply)
	}
	if got, _ := store.FindMCPServer("docs"); got.ToolRules["write_fiel"] != mcp.ToolNever {
		t.Fatalf("rule = %v, a warned rule is still stored", got.ToolRules)
	}
	reply, err = desk.run(t, "rule", args{"name": "docs", "tool": "read_file", "rule": "ask"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(reply, "does not expose") {
		t.Fatalf("reply = %q, a declared tool must not be warned", reply)
	}
}

func TestMCPRuleWarnsWhenTheServerWasNeverMeasured(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	desk.addDocs(t)
	reply, err := desk.run(t, "rule", args{"name": "docs", "tool": "write_file", "rule": "never"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reply, "has never been measured, so the tool name write_file could not be checked") {
		t.Fatalf("reply = %q, want the unverified tool name warned", reply)
	}
}

func TestMCPRuleDoesNotWarnUnverifiedOnceMeasured(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	desk.addDocs(t)
	if _, err := store.UpdateMCPServer("docs", func(s *mcp.Record) {
		s.Weight = &mcp.Weight{Tools: 1}
		s.Tools = []mcp.ToolInfo{{Name: "write_file"}}
	}); err != nil {
		t.Fatal(err)
	}
	reply, err := desk.run(t, "rule", args{"name": "docs", "tool": "write_file", "rule": "never"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(reply, "never been measured") {
		t.Fatalf("reply = %q, a measured server must not warn the tool name unverified", reply)
	}
}

func TestMCPListSaysRulesAreUncheckedUntilMeasured(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	store := desk.store
	desk.addDocs(t)
	if _, err := store.UpdateMCPServer("docs", func(s *mcp.Record) {
		s.ToolRules = map[string]mcp.ToolRule{"write_file": mcp.ToolNever}
	}); err != nil {
		t.Fatal(err)
	}
	list, err := desk.run(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, "not checked against the tools yet") {
		t.Fatalf("list = %q, want the unmeasured rules flagged", list)
	}
	if _, err = store.UpdateMCPServer("docs", func(s *mcp.Record) {
		s.Weight = &mcp.Weight{Tools: 1}
		s.Tools = []mcp.ToolInfo{{Name: "write_file"}}
	}); err != nil {
		t.Fatal(err)
	}
	list, err = desk.run(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(list, "not checked against the tools yet") {
		t.Fatalf("list = %q, measured rules must not be flagged", list)
	}
}

func TestMCPListShowsEachDetailLine(t *testing.T) {
	setDocs := func(update func(*mcp.Record)) func(*testing.T, *state.State) {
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
			setup: setDocs(func(s *mcp.Record) { s.EnvKeys = []string{"API_TOKEN"} }),
			want:  "\n  environment variables: API_TOKEN",
		},
		{
			name:  "journal",
			setup: setDocs(func(s *mcp.Record) { s.Journal = "booting" }),
			want:  "\n  journal: booting",
		},
		{
			name: "failed cause",
			setup: setDocs(func(s *mcp.Record) {
				s.Status = mcp.StatusFailed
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
			desk := newDesk(t, setup{probe: answering("", false)})
			store := desk.store
			desk.addDocs(t)
			tc.setup(t, store)
			list, err := desk.run(t, "list", nil)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(list, tc.want) {
				t.Fatalf("list = %q, want the line %q", list, tc.want)
			}
		})
	}
}
