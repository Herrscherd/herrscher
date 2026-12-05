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

func provisionFromPayload(t *testing.T, dir string, selection agent.MCPSelection) error {
	t.Helper()
	payload, err := mcpServersPayload(selection)
	if err != nil {
		t.Fatal(err)
	}
	return provisionWorktreeMCP(t.Context(), clitext.NewMessages(), i18n.English, dir, payload)
}

func TestRemoteMCPPayloadRoundTripsTheServers(t *testing.T) {
	dir := t.TempDir()
	if err := provisionFromPayload(t, dir, mcpSelection()); err != nil {
		t.Fatal(err)
	}
	document, err := os.ReadFile(filepath.Join(dir, ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(document), `"docs"`) {
		t.Fatalf(".mcp.json written from the payload misses the server docs:\n%s", document)
	}
}

func TestRemoteMCPPayloadBuildsNoLocalFile(t *testing.T) {
	scratch := t.TempDir()
	t.Setenv("TMPDIR", scratch)
	if _, err := mcpServersPayload(mcpSelection()); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(scratch)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("building the MCP payload left %d entries in TMPDIR", len(entries))
	}
}

func TestRemoteMCPEmptyPayloadClearsTheFilesHerrscherWrote(t *testing.T) {
	dir := t.TempDir()
	if err := provisionFromPayload(t, dir, mcpSelection()); err != nil {
		t.Fatal(err)
	}
	if err := provisionFromPayload(t, dir, agent.MCPSelection{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".mcp.json")); !os.IsNotExist(err) {
		t.Fatalf(".mcp.json survives an empty remote payload: %v", err)
	}
}

func TestRemoteMCPRefusesAHandEditedFile(t *testing.T) {
	dir := t.TempDir()
	if err := provisionFromPayload(t, dir, mcpSelection()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".mcp.json"), []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := provisionFromPayload(t, dir, agent.MCPSelection{})
	if err == nil || !strings.Contains(err.Error(), ".mcp.json") {
		t.Fatalf("the remote clear = %v, want the hand-edited .mcp.json named", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, ".mcp.json")); statErr != nil {
		t.Fatalf("a refused remote clear removed .mcp.json: %v", statErr)
	}
}

func TestRemoteMCPNeedsAWorktree(t *testing.T) {
	if err := provisionFromPayload(t, "", mcpSelection()); err == nil {
		t.Fatal("a remote MCP payload without a worktree must fail")
	}
}
