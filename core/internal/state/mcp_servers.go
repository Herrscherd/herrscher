package state

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
)

// ErrMCPServerExists reports an add of an MCP server name that is already registered.
var ErrMCPServerExists = errors.New("the MCP server is already registered")

// ErrUnknownMCPServer reports a command on an MCP server that is not registered.
var ErrUnknownMCPServer = errors.New("no such MCP server")

// MCPStatus is the state of a registered MCP server as the daemon last saw it.
type MCPStatus string

// The states of a registered MCP server.
const (
	MCPPending   MCPStatus = "pending"
	MCPConnected MCPStatus = "connected"
	MCPFailed    MCPStatus = "failed"
	MCPDisabled  MCPStatus = "disabled"
)

// MCPServer is one entry of the daemon's MCP registry. EnvKeys names the environment variables of the server, sorted: their
// values live in the vault, never in the state. Origin says where the server came from, empty when it was added by hand.
// Cause and Journal record the last probe that failed.
type MCPServer struct {
	Name      string     `json:"name"`
	Transport string     `json:"transport"`
	Command   string     `json:"command,omitempty"`
	Args      []string   `json:"args,omitempty"`
	URL       string     `json:"url,omitempty"`
	EnvKeys   []string   `json:"env_keys,omitempty"`
	Origin    string     `json:"origin,omitempty"`
	Status    MCPStatus  `json:"status"`
	Cause     string     `json:"cause,omitempty"`
	Journal   string     `json:"journal,omitempty"`
	Weight    *MCPWeight `json:"weight,omitempty"`
}

// MCPWeight is the size of the tool definitions of an MCP server, as its last successful start measured them.
type MCPWeight struct {
	Tools  int `json:"tools"`
	Bytes  int `json:"bytes"`
	Tokens int `json:"tokens"`
}

// SnapshotMCPServers returns a copy of the registered MCP servers, sorted by name.
func (s *State) SnapshotMCPServers() []MCPServer {
	s.mu.Lock()
	defer s.mu.Unlock()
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

// RemoveMCPServer drops the MCP server named name and reports whether it was there. The server also leaves every agent's set,
// the default set and every session cut, so a later server under the same name starts from nothing.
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
