package agent

import (
	"fmt"
	"sync"
)

// TransportStdio is the transport of an MCP server started as a local process.
const TransportStdio = "stdio"

const transportURL = "url"

// MCPServer is one server of the daemon's MCP registry as a provider configuration needs it.
type MCPServer struct {
	Name       string            `json:"name"`
	Type       string            `json:"type,omitempty"`
	URL        string            `json:"url,omitempty"`
	Command    string            `json:"command,omitempty"`
	Args       []string          `json:"args,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Disabled   bool              `json:"disabled,omitempty"`
	Unused     bool              `json:"unused,omitempty"`
	OAuth      bool              `json:"oauth,omitempty"`
	AlwaysLoad bool              `json:"alwaysLoad,omitempty"`
	Relayed    bool              `json:"-"`
}

// MCPSource returns the servers of the daemon's MCP registry, each with its environment values resolved.
type MCPSource func() ([]MCPServer, error)

// Once returns the source that resolves the registry on its first call and hands that same result to every later call: one provisioning pass reads the registry once, however many of its steps select servers.
func (source MCPSource) Once() MCPSource {
	return sync.OnceValues[[]MCPServer, error](source)
}

// MissingMCPEnvError reports an environment variable of a registered MCP server whose value the vault no longer holds.
type MissingMCPEnvError struct {
	Server string
	Key    string
}

func (e *MissingMCPEnvError) Error() string {
	return fmt.Sprintf("the vault holds no value for environment variable %q of MCP server %q, remove the server or add it again", e.Key, e.Server)
}

type mcpDocument struct {
	MCPServers map[string]mcpServerEntry `json:"mcpServers"`
}

type mcpServerEntry struct {
	Type          string            `json:"type,omitempty"`
	URL           string            `json:"url,omitempty"`
	Command       string            `json:"command,omitempty"`
	Args          []string          `json:"args,omitempty"`
	Env           map[string]string `json:"env,omitempty"`
	Headers       map[string]string `json:"headers,omitempty"`
	HeadersHelper string            `json:"headersHelper,omitempty"`
	AlwaysLoad    bool              `json:"alwaysLoad,omitempty"`
}

// Transport names how the server is reached: its declared type, else stdio for a command, else url for a URL.
func (s MCPServer) Transport() string {
	switch {
	case s.Type != "":
		return s.Type
	case s.Command != "":
		return TransportStdio
	case s.URL != "":
		return transportURL
	}
	return unknownName
}

// Stdio reports whether the server is started as a local process.
func (s MCPServer) Stdio() bool {
	return s.Transport() == TransportStdio
}
