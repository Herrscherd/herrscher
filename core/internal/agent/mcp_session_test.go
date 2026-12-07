package agent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const oauthTestURL = "https://mcp.example/mcp"

func TestSessionMCPConfigIsNilWithoutAnOAuthServer(t *testing.T) {
	body, err := SessionMCPConfig([]MCPServer{{Name: "docs", Command: "docs-mcp"}}, "/usr/bin/herrscher")
	if err != nil || body != nil {
		t.Fatalf("config = %q, %v; want nothing", body, err)
	}
}

func TestSessionMCPConfigNeedsTheBinaryToNameForAnOAuthServer(t *testing.T) {
	_, err := SessionMCPConfig([]MCPServer{{Name: "notion", URL: oauthTestURL, OAuth: true}}, "")
	if !errors.Is(err, ErrNoSelfBinary) {
		t.Fatalf("error = %v, want ErrNoSelfBinary", err)
	}
}

func TestSessionMCPConfigGivesEachOAuthServerAHeadersHelperAndNoStaticHeader(t *testing.T) {
	servers := []MCPServer{
		{Name: "notion", URL: oauthTestURL, OAuth: true, Headers: map[string]string{"Authorization": "Bearer stale"}},
		{Name: "docs", Command: "docs-mcp"},
	}
	body, err := SessionMCPConfig(servers, "/usr/bin/herrscher")
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(body, &document); err != nil {
		t.Fatal(err)
	}
	if len(document.MCPServers) != 1 {
		t.Fatalf("session config serves %v, want only notion", document.MCPServers)
	}
	entry := document.MCPServers["notion"]
	if got, want := entry["headersHelper"], "'/usr/bin/herrscher' mcp header 'notion'"; got != want {
		t.Fatalf("headersHelper = %v, want %q", got, want)
	}
	if _, static := entry["headers"]; static {
		t.Fatalf("session config carries a static header: %v", entry)
	}
	if entry["url"] != oauthTestURL {
		t.Fatalf("url = %v, want %s", entry["url"], oauthTestURL)
	}
}

func TestProvisionMCPKeepsOAuthServersOutOfTheClaudeFile(t *testing.T) {
	wt := t.TempDir()
	selection := MCPSelection{Servers: []MCPServer{
		{Name: "alpha", Command: "alpha-bin"},
		{Name: "notion", URL: oauthTestURL, OAuth: true},
	}}
	if err := ProvisionMCP(t.Context(), wt, selection); err != nil {
		t.Fatal(err)
	}
	document, err := os.ReadFile(filepath.Join(wt, ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := serverNames(t, document); !slices.Equal(got, []string{"alpha"}) {
		t.Fatalf(".mcp.json serves %v, want only alpha", got)
	}
}
