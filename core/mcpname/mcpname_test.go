package mcpname

import "testing"

func TestToolJoinsServerAndTool(t *testing.T) {
	if got := Tool("files", "read"); got != "mcp__files__read" {
		t.Fatalf("Tool = %q", got)
	}
}

func TestIsToolRecognisesThePrefixOnly(t *testing.T) {
	if !IsTool("mcp__files__read") {
		t.Fatal("an MCP tool name is not recognised")
	}
	if IsTool("mcpToolCall") {
		t.Fatal("a raw provider call name is taken for an MCP tool")
	}
}

func TestSplitReadsTheServerAndTheTool(t *testing.T) {
	server, tool, ok := Split("mcp__files__read", []string{"files"})
	if !ok || server != "files" || tool != "read" {
		t.Fatalf("Split = %q, %q, %v", server, tool, ok)
	}
}

func TestSplitKeepsDoubleUnderscoreInServerName(t *testing.T) {
	server, tool, ok := Split("mcp__my__srv__read__all", []string{"my__srv"})
	if !ok || server != "my__srv" || tool != "read__all" {
		t.Fatalf("Split = %q, %q, %v", server, tool, ok)
	}
}

func TestSplitPrefersTheLongestServerWhenOneIsAPrefixOfAnother(t *testing.T) {
	server, tool, ok := Split("mcp__a__b__read", []string{"a", "a__b"})
	if !ok || server != "a__b" || tool != "read" {
		t.Fatalf("Split = %q, %q, %v", server, tool, ok)
	}
}

func TestSplitRefusesAnUnknownServerOrAForeignName(t *testing.T) {
	if _, _, ok := Split("mcp__other__read", []string{"files"}); ok {
		t.Fatal("an unknown server is split")
	}
	if _, _, ok := Split("mcpToolCall", []string{"files"}); ok {
		t.Fatal("a raw provider call name is split")
	}
}
