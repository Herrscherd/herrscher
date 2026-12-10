package agent

import "testing"

const relayTestSecret = "SECRET-OAUTH-ACCESS-TOKEN"

func oauthRelayServers() []MCPServer {
	return []MCPServer{{
		Name:    "linear",
		URL:     "https://mcp.example.test/mcp",
		Headers: map[string]string{"Authorization": "Bearer " + relayTestSecret},
		OAuth:   true,
	}}
}

func TestRelayIsOmittedWhenTheBinaryCannotNameItself(t *testing.T) {
	for _, server := range relayServers(oauthRelayServers(), "") {
		if server.Name == "linear" {
			t.Fatalf("relayServers kept the relay entry %+v without a binary to run", server)
		}
	}
}
