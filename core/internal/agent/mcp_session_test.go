package agent

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
)

const oauthTestURL = "https://mcp.example/mcp"

func TestSessionMCPConfigIsNilWithoutAnOAuthServer(t *testing.T) {
	body, err := SessionMCPConfig([]MCPServer{{Name: "docs", Command: "docs-mcp"}}, "/usr/bin/herrscher")
	if err != nil || body != nil {
		t.Fatalf("config = %q, %v; want nothing", body, err)
	}
}

func TestSessionMCPConfigNeedsTheBinaryToNameForAnOAuthServer(t *testing.T) {
	_, err := SessionMCPConfig([]MCPServer{{Name: "nettle", URL: oauthTestURL, OAuth: true}}, "")
	if !errors.Is(err, ErrNoSelfBinary) {
		t.Fatalf("error = %v, want ErrNoSelfBinary", err)
	}
}

func TestSessionMCPConfigGivesEachOAuthServerAHeadersHelperAndNoStaticHeader(t *testing.T) {
	servers := []MCPServer{
		{Name: "nettle", URL: oauthTestURL, OAuth: true, Headers: map[string]string{"Authorization": "Bearer stale"}},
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
		t.Fatalf("session config serves %v, want only nettle", document.MCPServers)
	}
	entry := document.MCPServers["nettle"]
	if got, want := entry["headersHelper"], "'/usr/bin/herrscher' mcp header 'nettle'"; got != want {
		t.Fatalf("headersHelper = %v, want %q", got, want)
	}
	if _, static := entry["headers"]; static {
		t.Fatalf("session config carries a static header: %v", entry)
	}
	if entry["url"] != oauthTestURL {
		t.Fatalf("url = %v, want %s", entry["url"], oauthTestURL)
	}
}

func TestProvisionMCPRelaysAnOAuthServerInTheWorkspace(t *testing.T) {
	ensureFixtureDeclared()
	wt := t.TempDir()
	selection := MCPSelection{Servers: []MCPServer{
		{Name: "alpha", Command: "alpha-bin"},
		{Name: "nettle", URL: oauthTestURL, OAuth: true},
	}}
	if err := (Workspaces{}).ProvisionMCP(t.Context(), SessionWorkspace{Worktree: wt, Kind: backendfixture.Kind, Selection: selection}); err != nil {
		t.Fatal(err)
	}
	var workspace backendfixture.Workspace
	if err := json.Unmarshal(readFileBytes(t, filepath.Join(wt, fixtureFile)), &workspace); err != nil {
		t.Fatal(err)
	}
	nettle := serverNamed(t, workspace, "nettle")
	if nettle.URL != "" || !slices.Equal(nettle.Args, []string{"mcp", "relay", "nettle", oauthTestURL}) {
		t.Fatalf("nettle = %+v, want a relay without the server URL", nettle)
	}
}

func TestSessionMCPConfigCarriesAlwaysLoadOnlyWhenSet(t *testing.T) {
	servers := []MCPServer{
		{Name: "nettle", URL: oauthTestURL, OAuth: true, AlwaysLoad: true},
		{Name: "vault", URL: "https://vault.example/mcp", OAuth: true},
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
	if got := document.MCPServers["nettle"]["alwaysLoad"]; got != true {
		t.Fatalf("nettle alwaysLoad = %v, want true", got)
	}
	if _, set := document.MCPServers["vault"]["alwaysLoad"]; set {
		t.Fatalf("vault carries alwaysLoad without being set: %v", document.MCPServers["vault"])
	}
}

func TestProvisionMCPWritesAlwaysLoadForDirectAndRelayedServers(t *testing.T) {
	ensureFixtureDeclared()
	wt := t.TempDir()
	selection := MCPSelection{Servers: []MCPServer{
		{Name: "alpha", Command: "alpha-bin", AlwaysLoad: true},
		{Name: "beta", Command: "beta-bin"},
		{Name: "nettle", URL: oauthTestURL, OAuth: true, AlwaysLoad: true},
	}}
	if err := (Workspaces{}).ProvisionMCP(t.Context(), SessionWorkspace{Worktree: wt, Kind: backendfixture.Kind, Selection: selection}); err != nil {
		t.Fatal(err)
	}
	var workspace backendfixture.Workspace
	if err := json.Unmarshal(readFileBytes(t, filepath.Join(wt, fixtureFile)), &workspace); err != nil {
		t.Fatal(err)
	}
	if !serverNamed(t, workspace, "alpha").AlwaysLoad {
		t.Fatal("alpha lost its always load in the workspace")
	}
	if serverNamed(t, workspace, "beta").AlwaysLoad {
		t.Fatal("beta gained an always load it was never given")
	}
	if !serverNamed(t, workspace, "nettle").AlwaysLoad {
		t.Fatal("relayed nettle lost its always load in the workspace")
	}
}
