package state

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

// SnapshotMCPServers returns a copy of the registered MCP servers, sorted by name.
func (s *State) SnapshotMCPServers() []mcp.Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sortedMCPServersLocked()
}

func (s *State) sortedMCPServersLocked() []mcp.Record {
	servers := append([]mcp.Record(nil), s.MCPServers...)
	slices.SortFunc(servers, func(a, b mcp.Record) int {
		return cmp.Compare(a.Name, b.Name)
	})
	return servers
}

// FindMCPServer returns the registered MCP server named name.
func (s *State) FindMCPServer(name string) (mcp.Record, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.MCPServers {
		if s.MCPServers[idx].Name == name {
			return s.MCPServers[idx], true
		}
	}
	return mcp.Record{}, false
}

// AddMCPServers registers servers together or not at all: a name already taken, or repeated in servers, refuses the whole batch.
func (s *State) AddMCPServers(servers []mcp.Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	taken := make(map[string]bool, len(s.MCPServers)+len(servers))
	for idx := range s.MCPServers {
		taken[s.MCPServers[idx].Name] = true
	}
	for idx := range servers {
		name := servers[idx].Name
		if taken[name] {
			return fmt.Errorf("%w: %q", mcp.ErrServerExists, name)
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
func (s *State) SetMCPToolRule(name, tool string, rule mcp.ToolRule) (mcp.Record, error) {
	if !mcp.ValidToolName(tool) {
		return mcp.Record{}, fmt.Errorf("%w: %q", mcp.ErrInvalidTool, tool)
	}
	if _, ok := mcp.ParseToolRule(string(rule)); !ok {
		return mcp.Record{}, fmt.Errorf("%w: %q", mcp.ErrInvalidToolRule, rule)
	}
	return s.UpdateMCPServer(name, func(server *mcp.Record) {
		rules := maps.Clone(server.ToolRules)
		if rules == nil {
			rules = make(map[string]mcp.ToolRule, 1)
		}
		rules[tool] = rule
		server.ToolRules = rules
	})
}

// SetMCPDisabled turns the MCP server named name off or back on, and saves the result.
func (s *State) SetMCPDisabled(name string, disabled bool) (mcp.Record, error) {
	return s.UpdateMCPServer(name, func(server *mcp.Record) {
		if disabled {
			server.Status, server.Cause, server.Journal = mcp.StatusDisabled, "", ""
			return
		}
		if server.Status == mcp.StatusDisabled {
			server.Status = mcp.StatusPending
		}
	})
}

// UpdateMCPServer applies change to the stored record of name, under the state lock, and saves the result. change must not do I/O.
func (s *State) UpdateMCPServer(name string, change func(*mcp.Record)) (mcp.Record, error) {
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
	return mcp.Record{}, fmt.Errorf("%w: %q", mcp.ErrUnknownServer, name)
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
