package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func mcpSelection() agent.MCPSelection {
	return agent.MCPSelection{Servers: []agent.MCPServer{{Name: "docs", Command: "docs-bin"}}}
}

func TestStagedMCPTarCarriesTheProviderFilesAndTheFootprint(t *testing.T) {
	r, err := stageMCPTar(newHostMessages(), mcpSelection(), "/srv/work/proj/.herrscher-sessions/inst/s1")
	if err != nil {
		t.Fatal(err)
	}
	seen := readTarMembers(t, r)
	for _, want := range []string{".mcp.json", ".claude/settings.json", ".herrscher/mcp-footprint.json"} {
		if _, ok := seen[want]; !ok {
			t.Fatalf("the staged MCP tar misses %s, holds %v", want, seen)
		}
	}
	assertNoUnsafeMembers(t, seen)
}

func TestClearWorktreeMCPRemovesTheFilesHerrscherWrote(t *testing.T) {
	dir := t.TempDir()
	if err := agent.ProvisionMCP(t.Context(), dir, mcpSelection()); err != nil {
		t.Fatal(err)
	}
	if err := clearWorktreeMCP(t.Context(), clitext.NewMessages(), i18n.English, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".mcp.json")); !os.IsNotExist(err) {
		t.Fatalf(".mcp.json survives the remote clear: %v", err)
	}
}

func TestClearWorktreeMCPRefusesAHandEditedFile(t *testing.T) {
	dir := t.TempDir()
	if err := agent.ProvisionMCP(t.Context(), dir, mcpSelection()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".mcp.json"), []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := clearWorktreeMCP(t.Context(), clitext.NewMessages(), i18n.English, dir)
	if err == nil || !strings.Contains(err.Error(), ".mcp.json") {
		t.Fatalf("clearWorktreeMCP = %v, want the hand-edited .mcp.json named", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, ".mcp.json")); statErr != nil {
		t.Fatalf("a refused clear removed .mcp.json: %v", statErr)
	}
}

func TestClearWorktreeMCPNeedsAWorktree(t *testing.T) {
	if err := clearWorktreeMCP(t.Context(), clitext.NewMessages(), i18n.English, ""); err == nil {
		t.Fatal("a clear without a worktree must fail")
	}
}
