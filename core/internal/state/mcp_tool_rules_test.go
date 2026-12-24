package state

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

func TestRemovedServerTakesItsToolRulesAway(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.AddMCPServers([]mcp.Record{{Name: "docs", Transport: "stdio", Command: "docs-mcp", ToolRules: map[string]mcp.ToolRule{"write_file": mcp.ToolNever}}}); err != nil {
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
