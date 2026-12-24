package state

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

func TestSetMCPToolRuleStoresAndOverwritesTheRule(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	if err := s.AddMCPServers([]mcp.Record{{Name: "docs", Transport: "stdio", Command: "docs-mcp"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMCPToolRule("docs", "write_file", mcp.ToolNever); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMCPToolRule("docs", "write_file", mcp.ToolAsk); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMCPToolRule("docs", "read_file", mcp.ToolAuto); err != nil {
		t.Fatal(err)
	}
	back, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := back.FindMCPServer("docs")
	if len(got.ToolRules) != 2 || got.ToolRules["write_file"] != mcp.ToolAsk || got.ToolRules["read_file"] != mcp.ToolAuto {
		t.Fatalf("tool rules = %v, want the last rule of each tool after a reload", got.ToolRules)
	}
}

func TestSetMCPToolRuleRefusesBadInput(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.AddMCPServers([]mcp.Record{{Name: "docs", Transport: "stdio", Command: "docs-mcp"}}); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		tool string
		rule mcp.ToolRule
		want error
	}{
		{"unknown server", "read_file", mcp.ToolAuto, mcp.ErrUnknownServer},
		{"empty tool", "", mcp.ToolAuto, mcp.ErrInvalidTool},
		{"tool with a slash", "a/b", mcp.ToolAuto, mcp.ErrInvalidTool},
		{"rule not in the list", "read_file", mcp.ToolRule("always"), mcp.ErrInvalidToolRule},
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
	if err := s.AddMCPServers([]mcp.Record{{Name: "docs", Transport: "stdio", Command: "docs-mcp"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMCPToolRule("docs", "write_file", mcp.ToolNever); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoveMCPServer("docs"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddMCPServers([]mcp.Record{{Name: "docs", Transport: "stdio", Command: "docs-mcp"}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.FindMCPServer("docs"); len(got.ToolRules) != 0 {
		t.Fatalf("a re-added server kept the rules of the removed one: %v", got.ToolRules)
	}
}
