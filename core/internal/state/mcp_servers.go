package state

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
)

// ErrMCPServerExists reports an add of an MCP server name that is already registered.
var ErrMCPServerExists = errors.New("the MCP server is already registered")

// ErrUnknownMCPServer reports a command on an MCP server that is not registered.
var ErrUnknownMCPServer = errors.New("no such MCP server")

// ErrInvalidMCPTool reports a tool name that cannot name a tool of an MCP server.
var ErrInvalidMCPTool = errors.New("invalid MCP tool name")

// ErrInvalidMCPToolRule reports a rule word that names no MCP tool rule.
var ErrInvalidMCPToolRule = errors.New("invalid MCP tool rule")

// MCPToolRule is what herrscher does with one tool of an MCP server: run it without asking, ask first, or refuse it before it runs.
type MCPToolRule string

// The rules a tool of an MCP server can carry.
const (
	MCPToolAuto  MCPToolRule = "auto"
	MCPToolAsk   MCPToolRule = "ask"
	MCPToolNever MCPToolRule = "never"
)

var mcpToolNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)

// ValidMCPToolName reports whether name can name a tool of an MCP server in a rule.
func ValidMCPToolName(name string) bool {
	return mcpToolNamePattern.MatchString(name)
}

// MCPToolRules lists every rule a tool of an MCP server can carry, in the order they are declared.
func MCPToolRules() []MCPToolRule {
	return []MCPToolRule{MCPToolAuto, MCPToolAsk, MCPToolNever}
}

// ParseMCPToolRule reads a rule word and reports false for a word that names no rule.
func ParseMCPToolRule(word string) (MCPToolRule, bool) {
	rule := MCPToolRule(word)
	return rule, slices.Contains(MCPToolRules(), rule)
}

// MCPStatus is the state of a registered MCP server as the daemon last saw it.
type MCPStatus string

// The states of a registered MCP server.
const (
	MCPPending   MCPStatus = "pending"
	MCPConnected MCPStatus = "connected"
	MCPFailed    MCPStatus = "failed"
	MCPDisabled  MCPStatus = "disabled"
)

// MCPServer is one entry of the daemon's MCP registry.
type MCPServer struct {
	Name      string                 `json:"name"`
	Transport string                 `json:"transport"`
	Command   string                 `json:"command,omitempty"`
	Args      []string               `json:"args,omitempty"`
	URL       string                 `json:"url,omitempty"`
	EnvKeys   []string               `json:"env_keys,omitempty"`
	Origin    string                 `json:"origin,omitempty"`
	Status    MCPStatus              `json:"status"`
	Cause     string                 `json:"cause,omitempty"`
	Journal   string                 `json:"journal,omitempty"`
	Weight    *MCPWeight             `json:"weight,omitempty"`
	ToolRules map[string]MCPToolRule `json:"tool_rules,omitempty"`
	OAuth     *MCPOAuth              `json:"oauth,omitempty"`
	Owner     string                 `json:"owner,omitempty"`
}

// MCPOAuth is the sign in of an MCP server found by its protected resource metadata: the endpoints of its authorization server, the client registered for it and the resource the tokens are bound to. The tokens themselves live in the vault.
type MCPOAuth struct {
	AuthURL  string   `json:"auth_url"`
	TokenURL string   `json:"token_url"`
	ClientID string   `json:"client_id"`
	Resource string   `json:"resource"`
	Scopes   []string `json:"scopes,omitempty"`
}

// MCPWeight is the size of the tool definitions of an MCP server, as its last successful start measured them.
type MCPWeight struct {
	Tools     int      `json:"tools"`
	Bytes     int      `json:"bytes"`
	Tokens    int      `json:"tokens"`
	ToolNames []string `json:"tool_names,omitempty"`
}

// SnapshotMCPServers returns a copy of the registered MCP servers, sorted by name.
func (s *State) SnapshotMCPServers() []MCPServer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sortedMCPServersLocked()
}

func (s *State) sortedMCPServersLocked() []MCPServer {
	servers := append([]MCPServer(nil), s.MCPServers...)
	slices.SortFunc(servers, func(a, b MCPServer) int {
		return cmp.Compare(a.Name, b.Name)
	})
	return servers
}

// FindMCPServer returns the registered MCP server named name.
func (s *State) FindMCPServer(name string) (MCPServer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.MCPServers {
		if s.MCPServers[idx].Name == name {
			return s.MCPServers[idx], true
		}
	}
	return MCPServer{}, false
}

// AddMCPServers registers servers together or not at all: a name already taken, or repeated in servers, refuses the whole batch.
func (s *State) AddMCPServers(servers []MCPServer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	taken := make(map[string]bool, len(s.MCPServers)+len(servers))
	for idx := range s.MCPServers {
		taken[s.MCPServers[idx].Name] = true
	}
	for idx := range servers {
		name := servers[idx].Name
		if taken[name] {
			return fmt.Errorf("%w: %q", ErrMCPServerExists, name)
		}
		taken[name] = true
	}
	before := len(s.MCPServers)
	s.MCPServers = append(s.MCPServers, servers...)
	if err := s.saveLocked(); err != nil {
		s.MCPServers = s.MCPServers[:before]
		return err
	}
	return nil
}

// SetMCPToolRule sets the rule of one tool of the MCP server name, and saves it.
func (s *State) SetMCPToolRule(name, tool string, rule MCPToolRule) (MCPServer, error) {
	if !ValidMCPToolName(tool) {
		return MCPServer{}, fmt.Errorf("%w: %q", ErrInvalidMCPTool, tool)
	}
	if _, ok := ParseMCPToolRule(string(rule)); !ok {
		return MCPServer{}, fmt.Errorf("%w: %q", ErrInvalidMCPToolRule, rule)
	}
	return s.UpdateMCPServer(name, func(server *MCPServer) {
		rules := maps.Clone(server.ToolRules)
		if rules == nil {
			rules = make(map[string]MCPToolRule, 1)
		}
		rules[tool] = rule
		server.ToolRules = rules
	})
}

// SetMCPDisabled turns the MCP server named name off or back on, and saves the result.
func (s *State) SetMCPDisabled(name string, disabled bool) (MCPServer, error) {
	return s.UpdateMCPServer(name, func(server *MCPServer) {
		if disabled {
			server.Status, server.Cause, server.Journal = MCPDisabled, "", ""
			return
		}
		if server.Status == MCPDisabled {
			server.Status = MCPPending
		}
	})
}

// UpdateMCPServer applies change to the stored record of name, under the state lock, and saves the result. change must not do I/O.
func (s *State) UpdateMCPServer(name string, change func(*MCPServer)) (MCPServer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.MCPServers {
		if s.MCPServers[idx].Name != name {
			continue
		}
		previous := s.MCPServers[idx]
		change(&s.MCPServers[idx])
		if err := s.saveLocked(); err != nil {
			s.MCPServers[idx] = previous
			return previous, err
		}
		return s.MCPServers[idx], nil
	}
	return MCPServer{}, fmt.Errorf("%w: %q", ErrUnknownMCPServer, name)
}

// RemoveMCPServer drops the MCP server named name from the registry and from every set, and reports whether it was there.
func (s *State) RemoveMCPServer(name string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.MCPServers {
		if s.MCPServers[idx].Name != name {
			continue
		}
		previous := s.snapshotMCPUse()
		servers := slices.Clone(s.MCPServers)
		s.MCPServers = slices.Delete(s.MCPServers, idx, idx+1)
		s.pruneMCPUse(name)
		if err := s.saveLocked(); err != nil {
			s.MCPServers = servers
			s.restoreMCPUse(previous)
			return true, err
		}
		return true, nil
	}
	return false, nil
}
