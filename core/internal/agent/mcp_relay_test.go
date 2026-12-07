package agent

import (
	"strings"
	"testing"
)

const relayTestSecret = "SECRET-OAUTH-ACCESS-TOKEN"

func oauthRelayServers() []MCPServer {
	return []MCPServer{{
		Name:    "linear",
		URL:     "https://mcp.example.test/mcp",
		Headers: map[string]string{"Authorization": "Bearer " + relayTestSecret},
		OAuth:   true,
	}}
}

func providerFileText(t *testing.T, backend, rel string) string {
	t.Helper()
	files, err := Agent{Backend: backend}.providerFiles(MCPSelection{Servers: oauthRelayServers()}, "/wt")
	if err != nil {
		t.Fatalf("providerFiles: %v", err)
	}
	for _, file := range files {
		if file.rel == rel {
			return string(file.content)
		}
	}
	t.Fatalf("no %s among the provider files", rel)
	return ""
}

func TestCursorReachesAnOAuthServerThroughTheRelayWithoutTheToken(t *testing.T) {
	document := providerFileText(t, backendCodex, cursorMCPFile)
	if strings.Contains(document, relayTestSecret) {
		t.Fatalf("%s holds the OAuth token:\n%s", cursorMCPFile, document)
	}
	if !strings.Contains(document, `"mcp"`) || !strings.Contains(document, `"relay"`) || !strings.Contains(document, `"linear"`) || !strings.Contains(document, "https://mcp.example.test/mcp") {
		t.Fatalf("%s does not carry the relay entry:\n%s", cursorMCPFile, document)
	}
	if strings.Contains(document, "Authorization") {
		t.Fatalf("%s still writes an Authorization header:\n%s", cursorMCPFile, document)
	}
}

func TestCodexReachesAnOAuthServerThroughTheRelayForwardingOnlyNames(t *testing.T) {
	document := providerFileText(t, backendCodex, codexMCPFile)
	if strings.Contains(document, relayTestSecret) {
		t.Fatalf("%s holds the OAuth token:\n%s", codexMCPFile, document)
	}
	if !strings.Contains(document, `env_vars = ["HERRSCHER_SESSION", "HERRSCHER_SESSION_TOKEN"]`) {
		t.Fatalf("%s does not forward the session variables by name:\n%s", codexMCPFile, document)
	}
	if !strings.Contains(document, `[mcp_servers.linear]`) || !strings.Contains(document, `args = ["mcp", "relay", "linear", "https://mcp.example.test/mcp"]`) {
		t.Fatalf("%s does not declare the relay server:\n%s", codexMCPFile, document)
	}
}

func TestClaudeKeepsOAuthServersOutOfItsFileAsBefore(t *testing.T) {
	document := providerFileText(t, backendCodex, claudeMCPFile)
	if strings.Contains(document, "linear") || strings.Contains(document, relayTestSecret) {
		t.Fatalf("%s changed for an OAuth server:\n%s", claudeMCPFile, document)
	}
}

func TestRelayIsOmittedWhenTheBinaryCannotNameItself(t *testing.T) {
	for _, server := range relayServers(oauthRelayServers(), "") {
		if server.Name == "linear" {
			t.Fatalf("relayServers kept the relay entry %+v without a binary to run", server)
		}
	}
	codex, err := Agent{Backend: backendCodex}.codexServers(oauthRelayServers(), "")
	if err != nil {
		t.Fatalf("codexServers: %v", err)
	}
	if len(codex) != 0 {
		t.Fatalf("codexServers = %+v, want no entry without a binary to run", codex)
	}
}
