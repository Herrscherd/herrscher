package state

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestSetMCPToolRuleStoresAndOverwritesTheRule(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	if err := s.AddMCPServers([]MCPServer{{Name: "docs", Transport: "stdio", Command: "docs-mcp"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMCPToolRule("docs", "write_file", MCPToolNever); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMCPToolRule("docs", "write_file", MCPToolAsk); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMCPToolRule("docs", "read_file", MCPToolAuto); err != nil {
		t.Fatal(err)
	}
	back, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := back.FindMCPServer("docs")
	if len(got.ToolRules) != 2 || got.ToolRules["write_file"] != MCPToolAsk || got.ToolRules["read_file"] != MCPToolAuto {
		t.Fatalf("tool rules = %v, want the last rule of each tool after a reload", got.ToolRules)
	}
}

func TestSetMCPToolRuleRefusesBadInput(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.AddMCPServers([]MCPServer{{Name: "docs", Transport: "stdio", Command: "docs-mcp"}}); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		tool string
		rule MCPToolRule
		want error
	}{
		{"unknown server", "read_file", MCPToolAuto, ErrUnknownMCPServer},
		{"empty tool", "", MCPToolAuto, ErrInvalidMCPTool},
		{"tool with a slash", "a/b", MCPToolAuto, ErrInvalidMCPTool},
		{"rule not in the list", "read_file", MCPToolRule("always"), ErrInvalidMCPToolRule},
	}
	for _, tc := range cases {
		server := "docs"
		if tc.name == "unknown server" {
			server = "ghost"
		}
		if _, err := s.SetMCPToolRule(server, tc.tool, tc.rule); !errors.Is(err, tc.want) {
			t.Fatalf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
	}
	if got, _ := s.FindMCPServer("docs"); len(got.ToolRules) != 0 {
		t.Fatalf("refused rules were kept: %v", got.ToolRules)
	}
}

func TestRemovedServerTakesItsToolRulesAway(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.AddMCPServers([]MCPServer{{Name: "docs", Transport: "stdio", Command: "docs-mcp"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMCPToolRule("docs", "write_file", MCPToolNever); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoveMCPServer("docs"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddMCPServers([]MCPServer{{Name: "docs", Transport: "stdio", Command: "docs-mcp"}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.FindMCPServer("docs"); len(got.ToolRules) != 0 {
		t.Fatalf("a re-added server kept the rules of the removed one: %v", got.ToolRules)
	}
}
