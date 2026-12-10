package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func mcpSelection() agent.MCPSelection {
	return agent.MCPSelection{Servers: []agent.MCPServer{{Name: "docs", Command: "docs-bin"}}}
}

func provisionFromPayload(t *testing.T, dir string, selection agent.MCPSelection) error {
	t.Helper()
	payload, err := mcpServersPayload(backendfixture.Kind, selection, false)
	if err != nil {
		t.Fatal(err)
	}
	return provisionWorktreeMCP(t.Context(), clitext.NewMessages(), i18n.English, dir, payload)
}

func TestRemoteMCPPayloadRoundTripsTheServersToTheBackend(t *testing.T) {
	declareWorkspaceBackend(t)
	dir := t.TempDir()
	if err := provisionFromPayload(t, dir, mcpSelection()); err != nil {
		t.Fatal(err)
	}
	var document backendfixture.Workspace
	raw, err := os.ReadFile(filepath.Join(dir, backendfixture.WorkspaceFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	if len(document.Servers) == 0 || document.Servers[0].Name != "docs" {
		t.Fatalf("the backend received %+v, want the server docs", document.Servers)
	}
}

func TestRemoteMCPPayloadBuildsNoLocalFile(t *testing.T) {
	scratch := t.TempDir()
	t.Setenv("TMPDIR", scratch)
	if _, err := mcpServersPayload(backendfixture.Kind, mcpSelection(), false); err != nil {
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

func TestRemoteMCPRefusesAHandEditedFile(t *testing.T) {
	declareWorkspaceBackend(t)
	dir := t.TempDir()
	if err := provisionFromPayload(t, dir, mcpSelection()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, backendfixture.WorkspaceFile), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := provisionFromPayload(t, dir, mcpSelection())
	if err == nil || !strings.Contains(err.Error(), backendfixture.WorkspaceFile) {
		t.Fatalf("the remote provision = %v, want the hand-edited %s named", err, backendfixture.WorkspaceFile)
	}
}

func TestRemoteMCPNeedsAWorktree(t *testing.T) {
	if err := provisionFromPayload(t, "", mcpSelection()); err == nil {
		t.Fatal("a remote MCP payload without a worktree must fail")
	}
}

func TestRemoteMCPPayloadCarriesTheSelfToolsSwitchToTheRemoteDaemon(t *testing.T) {
	declareWorkspaceBackend(t)
	for _, off := range []bool{true, false} {
		dir := t.TempDir()
		payload, err := mcpServersPayload(backendfixture.Kind, mcpSelection(), off)
		if err != nil {
			t.Fatal(err)
		}
		if err = provisionWorktreeMCP(t.Context(), clitext.NewMessages(), i18n.English, dir, payload); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(dir, backendfixture.WorkspaceFile))
		if err != nil {
			t.Fatal(err)
		}
		var document backendfixture.Workspace
		if err := json.Unmarshal(raw, &document); err != nil {
			t.Fatal(err)
		}
		served := slices.ContainsFunc(document.Servers, func(server backendfixture.WorkspaceServer) bool { return server.Name == agent.SelfToolsServer })
		if served == off {
			t.Fatalf("the remote workspace serves %s = %v with the switch off = %v", agent.SelfToolsServer, served, off)
		}
	}
}
