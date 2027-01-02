// Package mcp holds the words of the daemon's MCP servers: the record the registry keeps, the server a record resolves to and the
// rules their names obey.
package mcp

import (
	"regexp"
	"slices"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrServerExists reports an add of an MCP server name that is already registered.
var ErrServerExists = localized.NewSentinel(clitext.StateFaultMCPServerExists, "the MCP server is already registered")

// ErrUnknownServer reports a command on an MCP server that is not registered.
var ErrUnknownServer = localized.NewSentinel(clitext.StateFaultUnknownMCPServer, "no such MCP server")

// ErrInvalidTool reports a tool name that cannot name a tool of an MCP server.
var ErrInvalidTool = localized.NewSentinel(clitext.StateFaultInvalidMCPTool, "invalid MCP tool name")

// ErrInvalidToolRule reports a rule word that names no MCP tool rule.
var ErrInvalidToolRule = localized.NewSentinel(clitext.StateFaultInvalidMCPToolRule, "invalid MCP tool rule")

// Loading is how the CLI loads the tools of an MCP server: from the start of the session (always) or when the model asks for them (on_demand).
type Loading string

// The loadings an MCP server can carry.
const (
	LoadAlways   Loading = "always"
	LoadOnDemand Loading = "on_demand"
)

// Loadings lists every loading an MCP server can carry, in the order they are declared.
func Loadings() []Loading {
	return []Loading{LoadAlways, LoadOnDemand}
}

// ParseLoading reads a loading word and reports false for a word that names no loading.
func ParseLoading(word string) (Loading, bool) {
	loading := Loading(word)
	return loading, slices.Contains(Loadings(), loading)
}

// ToolRule is what herrscher does with one tool of an MCP server: run it without asking, ask first, or refuse it before it runs.
type ToolRule string

// The rules a tool of an MCP server can carry.
const (
	ToolAuto  ToolRule = "auto"
	ToolAsk   ToolRule = "ask"
	ToolNever ToolRule = "never"
)

var toolNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)

// ValidToolName reports whether name can name a tool of an MCP server in a rule.
func ValidToolName(name string) bool {
	return toolNamePattern.MatchString(name)
}

// ToolRules lists every rule a tool of an MCP server can carry, in the order they are declared.
func ToolRules() []ToolRule {
	return []ToolRule{ToolAuto, ToolAsk, ToolNever}
}

// ParseToolRule reads a rule word and reports false for a word that names no rule.
func ParseToolRule(word string) (ToolRule, bool) {
	rule := ToolRule(word)
	return rule, slices.Contains(ToolRules(), rule)
}

// Status is the state of a registered MCP server as the daemon last saw it.
type Status string

// The states of a registered MCP server.
const (
	StatusPending   Status = "pending"
	StatusConnected Status = "connected"
	StatusFailed    Status = "failed"
	StatusDisabled  Status = "disabled"
)

// Record is one entry of the daemon's MCP registry.
type Record struct {
	Name        string              `json:"name"`
	Transport   string              `json:"transport"`
	Command     string              `json:"command,omitempty"`
	Args        []string            `json:"args,omitempty"`
	URL         string              `json:"url,omitempty"`
	EnvKeys     []string            `json:"env_keys,omitempty"`
	Origin      string              `json:"origin,omitempty"`
	Status      Status              `json:"status"`
	Cause       string              `json:"cause,omitempty"`
	Journal     string              `json:"journal,omitempty"`
	Weight      *Weight             `json:"weight,omitempty"`
	Description string              `json:"description,omitempty"`
	Display     *Display            `json:"display,omitempty"`
	Tools       []ToolInfo          `json:"tools,omitempty"`
	ToolRules   map[string]ToolRule `json:"tool_rules,omitempty"`
	OAuth       *OAuth              `json:"oauth,omitempty"`
	Owner       string              `json:"owner,omitempty"`
}

// OAuth is the sign in of an MCP server found by its protected resource metadata: the endpoints of its authorization server, the client registered for it and the resource the tokens are bound to. The tokens themselves live in the vault.
type OAuth struct {
	AuthURL  string   `json:"auth_url"`
	TokenURL string   `json:"token_url"`
	ClientID string   `json:"client_id"`
	Resource string   `json:"resource"`
	Scopes   []string `json:"scopes,omitempty"`
}

// Display is the title and the icon an MCP server gives itself, as its last successful start reported them.
type Display struct {
	Name string `json:"name,omitempty"`
	Icon string `json:"icon,omitempty"`
}

// ToolInfo is one tool of an MCP server as its last successful start listed it.
type ToolInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
}

// Weight is the size of the tool definitions of an MCP server, as its last successful start measured them.
type Weight struct {
	Tools  int `json:"tools"`
	Bytes  int `json:"bytes"`
	Tokens int `json:"tokens"`
}

// Listing is the registry with the sets that decide its use, read together.
type Listing struct {
	Servers    []Record
	AgentUse   map[string][]string
	Defaults   []string
	AlwaysLoad []string
}
