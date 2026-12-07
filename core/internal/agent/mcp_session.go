package agent

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/shellquote"
)

// ErrNoSelfBinary reports that a session's OAuth servers need the herrscher binary to name in their headers helper, and it is unknown.
var ErrNoSelfBinary = errors.New("no herrscher binary to name in the MCP headers helper")

func withoutOAuth(servers []MCPServer) []MCPServer {
	kept := make([]MCPServer, 0, len(servers))
	for idx := range servers {
		if !servers[idx].OAuth {
			kept = append(kept, servers[idx])
		}
	}
	return kept
}

// SessionMCPConfig is the per-session MCP config file for the OAuth servers, each with a headers helper that asks the daemon for its header, or nil when no server is OAuth.
func SessionMCPConfig(servers []MCPServer, self string) ([]byte, error) {
	oauth := slices.DeleteFunc(slices.Clone(servers), func(server MCPServer) bool { return !server.OAuth })
	if len(oauth) == 0 {
		return nil, nil
	}
	if self == "" {
		return nil, ErrNoSelfBinary
	}
	document := mcpDocument{MCPServers: make(map[string]mcpServerEntry, len(oauth))}
	for idx := range oauth {
		document.MCPServers[oauth[idx].Name] = mcpServerEntry{
			Type:          oauth[idx].Transport(),
			URL:           oauth[idx].URL,
			HeadersHelper: shellquote.Quote(self) + " mcp header " + shellquote.Quote(oauth[idx].Name),
		}
	}
	return json.MarshalIndent(document, "", "  ")
}
