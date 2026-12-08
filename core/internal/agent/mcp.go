package agent

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/Herrscherd/herrscher/core/config"
)

// TransportStdio is the transport of an MCP server started as a local process.
const TransportStdio = "stdio"

const transportURL = "url"

var mcpNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,31}$`)

// MCPServer is one server of the daemon's MCP registry as a provider configuration needs it.
type MCPServer struct {
	Name     string            `json:"name"`
	Type     string            `json:"type,omitempty"`
	URL      string            `json:"url,omitempty"`
	Command  string            `json:"command,omitempty"`
	Args     []string          `json:"args,omitempty"`
	Env      map[string]string `json:"env,omitempty"`
	Headers  map[string]string `json:"headers,omitempty"`
	Disabled bool              `json:"disabled,omitempty"`
	Unused   bool              `json:"unused,omitempty"`
	OAuth    bool              `json:"oauth,omitempty"`
	Relayed  bool              `json:"-"`
}

// MCPSource returns the servers of the daemon's MCP registry, each with its environment values resolved.
type MCPSource func() ([]MCPServer, error)

// Once returns the source that resolves the registry on its first call and hands that same result to every later call: one provisioning pass reads the registry once, however many of its steps select servers.
func (source MCPSource) Once() MCPSource {
	return sync.OnceValues[[]MCPServer, error](source)
}

// InvalidMCPNameError reports a server name outside the characters a server may carry: letters, digits, dash and underscore, starting with a letter or a digit, at most 32 characters.
type InvalidMCPNameError struct {
	Name string
}

func (e *InvalidMCPNameError) Error() string {
	return fmt.Sprintf("MCP server name %q is not valid", e.Name)
}

// InvalidMCPEnvKeyError reports an environment variable name of a server that cannot be kept: empty, holding '=', a NUL or a line break, or giving a vault entry name that is not valid.
type InvalidMCPEnvKeyError struct {
	Server string
	Key    string
	Reason MCPEnvKeyReason
}

// MCPEnvKeyReason names why an environment variable name is refused.
type MCPEnvKeyReason string

// The reasons an environment variable name is refused.
const (
	MCPEnvKeyEmpty   MCPEnvKeyReason = "empty"
	MCPEnvKeyEquals  MCPEnvKeyReason = "equals"
	MCPEnvKeyNUL     MCPEnvKeyReason = "nul"
	MCPEnvKeyNewline MCPEnvKeyReason = "newline"
	MCPEnvKeyVault   MCPEnvKeyReason = "vault"
)

func (e *InvalidMCPEnvKeyError) Error() string {
	return fmt.Sprintf("environment variable %q of MCP server %q is not valid: %s", e.Key, e.Server, e.Reason)
}

// MissingMCPEnvError reports an environment variable of a registered MCP server whose value the vault no longer holds.
type MissingMCPEnvError struct {
	Server string
	Key    string
}

func (e *MissingMCPEnvError) Error() string {
	return fmt.Sprintf("the vault holds no value for environment variable %q of MCP server %q, remove the server or add it again", e.Key, e.Server)
}

// UnsupportedMCPTransportError reports a server whose transport the named provider cannot run.
type UnsupportedMCPTransportError struct {
	Provider  string
	Server    string
	Transport string
}

func (e *UnsupportedMCPTransportError) Error() string {
	return fmt.Sprintf("%s: MCP server %q uses transport %q, which %s does not support", ErrUnsupportedMCPTransport, e.Server, e.Transport, e.Provider)
}

func (e *UnsupportedMCPTransportError) Unwrap() error {
	return ErrUnsupportedMCPTransport
}

// ValidMCPName reports whether name is a server name the registry accepts.
func ValidMCPName(name string) bool {
	return mcpNamePattern.MatchString(name)
}

// CheckMCPEnvKey returns the reason key cannot name an environment variable of server, or nil when it can.
func CheckMCPEnvKey(server, key string) error {
	reason := envKeyReason(server, key)
	if reason == "" {
		return nil
	}
	return &InvalidMCPEnvKeyError{Server: server, Key: key, Reason: reason}
}

func envKeyReason(server, key string) MCPEnvKeyReason {
	switch {
	case key == "":
		return MCPEnvKeyEmpty
	case strings.Contains(key, "="):
		return MCPEnvKeyEquals
	case strings.ContainsRune(key, 0):
		return MCPEnvKeyNUL
	case strings.ContainsAny(key, "\r\n"):
		return MCPEnvKeyNewline
	case !config.ValidVaultName(VaultNameOfEnv(server, key)):
		return MCPEnvKeyVault
	}
	return ""
}

// VaultNameOfEnv is the name of the vault entry that holds the value of an environment variable of an MCP server.
func VaultNameOfEnv(server, key string) string {
	return "mcp." + server + "." + key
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
}

// ParseMCPServers reads the servers of an mcp.json document sorted by name, refusing those the registry cannot keep.
func ParseMCPServers(raw []byte) ([]MCPServer, error) {
	var document mcpDocument
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, fmt.Errorf("parse mcp.json: %w", RedactJSONError(err))
	}
	servers := make([]MCPServer, 0, len(document.MCPServers))
	for _, name := range slices.Sorted(maps.Keys(document.MCPServers)) {
		entry := document.MCPServers[name]
		server := MCPServer{Name: name, Type: entry.Type, URL: entry.URL, Command: entry.Command, Args: entry.Args, Env: entry.Env}
		if err := checkMCPName(server); err != nil {
			return nil, err
		}
		if err := checkMCPCommand(server); err != nil {
			return nil, err
		}
		servers = append(servers, server)
	}
	return servers, nil
}

func checkMCPName(server MCPServer) error {
	if strings.TrimSpace(server.Name) == "" {
		return ErrEmptyMCPServerName
	}
	if !ValidMCPName(server.Name) {
		return &InvalidMCPNameError{Name: server.Name}
	}
	for _, key := range slices.Sorted(maps.Keys(server.Env)) {
		if err := CheckMCPEnvKey(server.Name, key); err != nil {
			return err
		}
	}
	return nil
}

func checkMCPCommand(server MCPServer) error {
	runsLocally := server.Type == "" || server.Type == TransportStdio
	if runsLocally && strings.TrimSpace(server.Command) == "" {
		return fmt.Errorf("%w %q", ErrMissingMCPCommand, server.Name)
	}
	return nil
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
	return "unknown"
}

// Stdio reports whether the server is started as a local process.
func (s MCPServer) Stdio() bool {
	return s.Transport() == TransportStdio
}
