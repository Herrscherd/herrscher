package state

import (
	"errors"
	"testing"
)

func serverWithRules(rules map[string]string) map[string]any {
	return map[string]any{
		"format": CurrentFormat,
		"mcpServers": []map[string]any{{
			"name":       "docs",
			"transport":  "stdio",
			"command":    "docs-mcp",
			"status":     "connected",
			"tool_rules": rules,
		}},
	}
}

func TestAnUnknownMCPToolRuleRefusesTheState(t *testing.T) {
	path := writeRawState(t, serverWithRules(map[string]string{"search": "sometimes"}))
	for _, load := range []func(string) (*State, error){LoadState, ReadState} {
		_, err := load(path)
		var unknown *UnknownMCPToolRuleError
		if !errors.As(err, &unknown) {
			t.Fatalf("a rule word the build does not define gave %v, want an UnknownMCPToolRuleError", err)
		}
		if unknown.Server != "docs" || unknown.Tool != "search" || unknown.Rule != "sometimes" {
			t.Fatalf("the error names %+v, want the docs server, the search tool and the word sometimes", unknown)
		}
		if !errors.Is(err, ErrInvalidMCPToolRule) {
			t.Fatalf("the error %v must wrap ErrInvalidMCPToolRule", err)
		}
	}
}

func TestAKnownMCPToolRuleLoads(t *testing.T) {
	path := writeRawState(t, serverWithRules(map[string]string{"search": "ask", "write_file": "never"}))
	st, err := LoadState(path)
	if err != nil {
		t.Fatalf("known rule words gave %v, want the state to load", err)
	}
	server, ok := st.FindMCPServer("docs")
	if !ok || server.ToolRules["search"] != MCPToolAsk || server.ToolRules["write_file"] != MCPToolNever {
		t.Fatalf("the rules loaded as %+v, want search ask and write_file never", server.ToolRules)
	}
}
