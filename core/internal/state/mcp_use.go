package state

import (
	"fmt"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/selftools"
)

// MCPUseCapture is the state of the MCP sets at one moment, agents without a declared set included, to be put back exactly.
type MCPUseCapture struct {
	agents   map[string][]string
	defaults []string
	always   []string
	cuts     map[string][]string
}

func identityName(name string) string {
	return name
}

func mcpCutOf(session *Session) []string {
	return session.MCPOff
}

func (s *State) mcpUse() useSets[string] {
	return useSets[string]{keyOf: identityName, agents: &s.MCPAgentUse, defaults: &s.MCPDefaultUse}
}

func (s *State) snapshotMCPUse() MCPUseCapture {
	cuts := make(map[string][]string, len(s.Sessions))
	for idx := range s.Sessions {
		cuts[s.Sessions[idx].Name] = slices.Clone(s.Sessions[idx].MCPOff)
	}
	sets := s.mcpUse().capture()
	return MCPUseCapture{agents: sets.agents, defaults: sets.defaults, always: slices.Clone(s.MCPAlwaysLoad), cuts: cuts}
}

func (s *State) restoreMCPUse(previous MCPUseCapture) {
	s.mcpUse().restore(useCapture[string]{agents: previous.agents, defaults: previous.defaults})
	s.MCPAlwaysLoad = slices.Clone(previous.always)
	for idx := range s.Sessions {
		if cut, found := previous.cuts[s.Sessions[idx].Name]; found {
			s.Sessions[idx].MCPOff = slices.Clone(cut)
		}
	}
}

// CaptureMCPUse returns the MCP sets as they are now, for RestoreMCPUse.
func (s *State) CaptureMCPUse() MCPUseCapture {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotMCPUse()
}

// RestoreMCPUse puts the MCP sets of previous back as they were captured, then saves them.
func (s *State) RestoreMCPUse(previous MCPUseCapture) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.restoreMCPUse(previous)
	return s.saveLocked()
}

func (s *State) pruneMCPUse(name string) {
	s.mcpUse().prune(name)
	s.MCPAlwaysLoad = withoutEntry(s.MCPAlwaysLoad, name, identityName)
	for idx := range s.Sessions {
		s.Sessions[idx].MCPOff = withoutEntry(s.Sessions[idx].MCPOff, name, identityName)
	}
}

func (s *State) registeredLocked(name string) bool {
	return slices.ContainsFunc(s.MCPServers, func(server mcp.Record) bool { return server.Name == name })
}

func (s *State) cuttableLocked(name string) bool {
	return name == selftools.ServerName || s.registeredLocked(name)
}

// SetMCPAgentUse adds server to the set of agent agentName, or removes it.
func (s *State) SetMCPAgentUse(agentName, server string, use bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.registeredLocked(server) {
		return fmt.Errorf("%w: %q", mcp.ErrUnknownServer, server)
	}
	previous := s.snapshotMCPUse()
	s.mcpUse().setAgent(agentName, server, use)
	return s.commitUseLocked(func() { s.restoreMCPUse(previous) })
}

// SetMCPDefaultUse adds server to the default set, which every session without an agent uses, or removes it.
func (s *State) SetMCPDefaultUse(server string, use bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.registeredLocked(server) {
		return fmt.Errorf("%w: %q", mcp.ErrUnknownServer, server)
	}
	previous := s.snapshotMCPUse()
	s.mcpUse().setDefault(server, use)
	return s.commitUseLocked(func() { s.restoreMCPUse(previous) })
}

// SetMCPAlwaysLoad asks the CLI to load the tools of server from the start of every session that keeps it, or lets the CLI decide.
func (s *State) SetMCPAlwaysLoad(server string, always bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.registeredLocked(server) {
		return fmt.Errorf("%w: %q", mcp.ErrUnknownServer, server)
	}
	previous := s.snapshotMCPUse()
	if always {
		s.MCPAlwaysLoad = withEntry(s.MCPAlwaysLoad, server, identityName)
	} else {
		s.MCPAlwaysLoad = withoutEntry(s.MCPAlwaysLoad, server, identityName)
	}
	return s.commitUseLocked(func() { s.restoreMCPUse(previous) })
}

// MCPAlwaysLoaded returns the names of the servers whose tools load from the start, as a copy.
func (s *State) MCPAlwaysLoaded() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.MCPAlwaysLoad)
}

// SetSessionMCPCut cuts server for the session named session, or lets it back in. The agent's set is left as it is.
func (s *State) SetSessionMCPCut(session, server string, cut bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.cuttableLocked(server) {
		return fmt.Errorf("%w: %q", mcp.ErrUnknownServer, server)
	}
	idx, found := s.sessionIndexLocked(session)
	if !found {
		return fmt.Errorf("%w: %q", errNoSession, session)
	}
	previous := s.snapshotMCPUse()
	if cut {
		s.Sessions[idx].MCPOff = withEntry(s.Sessions[idx].MCPOff, server, identityName)
	} else {
		s.Sessions[idx].MCPOff = withoutEntry(s.Sessions[idx].MCPOff, server, identityName)
	}
	return s.commitUseLocked(func() { s.restoreMCPUse(previous) })
}

// MarkMCPPending records the sessions a change of the MCP sets may regenerate, and saves the record before the change writes anything.
func (s *State) MarkMCPPending(sessions []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return setAndSaveLocked(s, &s.MCPPending, slices.Clone(sessions))
}

// ClearMCPPending forgets the record once every session holds the sets the change settled on.
func (s *State) ClearMCPPending() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.MCPPending) == 0 {
		return nil
	}
	return setAndSaveLocked[[]string](s, &s.MCPPending, nil)
}

// MCPPendingSessions returns the sessions a change of the MCP sets was regenerating when the daemon stopped, empty when none was.
func (s *State) MCPPendingSessions() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.MCPPending)
}

// MCPUseSnapshot returns the agents' sets and the default set, for listing.
func (s *State) MCPUseSnapshot() (map[string][]string, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneUses(s.MCPAgentUse), slices.Clone(s.MCPDefaultUse)
}

// MCPListingSnapshot returns the registry sorted by name with the agents' sets and the default set, all read under one lock so a listing never mixes two states.
func (s *State) MCPListingSnapshot() mcp.Listing {
	s.mu.Lock()
	defer s.mu.Unlock()
	return mcp.Listing{
		Servers:    s.sortedMCPServersLocked(),
		AgentUse:   cloneUses(s.MCPAgentUse),
		Defaults:   slices.Clone(s.MCPDefaultUse),
		AlwaysLoad: slices.Clone(s.MCPAlwaysLoad),
	}
}

// SelfToolsCut reports whether the session named session has cut the herrscher tools of its own.
func (s *State) SelfToolsCut(session string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.cutLocked(session), selftools.ServerName)
}

// ServedMCPNames returns the names of the registered servers an agent, or a session without one that inherits from parent, keeps before the session's own cut.
func (s *State) ServedMCPNames(agentName, parent string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.servedLocked(agentName, parent)
}

// SessionMCPSets is the MCP servers a session holds before its own cuts, and the names it cut, herrscher included.
type SessionMCPSets struct {
	Served []string
	Cut    []string
}

// MCPSetsOf returns the MCP sets of every session by name, read under one lock so a listing never mixes two states.
func (s *State) MCPSetsOf() map[string]SessionMCPSets {
	s.mu.Lock()
	defer s.mu.Unlock()
	sets := make(map[string]SessionMCPSets, len(s.Sessions))
	for idx := range s.Sessions {
		session := &s.Sessions[idx]
		sets[session.Name] = SessionMCPSets{Served: s.servedLocked(session.Agent, session.Parent), Cut: slices.Clone(session.MCPOff)}
	}
	return sets
}

// ActiveMCPNames returns the names of the registered servers a session keeps, before the global switch is applied.
func (s *State) ActiveMCPNames(agentName, parent, session string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	cut := s.cutLocked(session)
	return slices.DeleteFunc(s.servedLocked(agentName, parent), func(name string) bool { return slices.Contains(cut, name) })
}

func (s *State) servedLocked(agentName, parent string) []string {
	return slices.Clone(s.mcpUse().inherited(s, agentName, parent, 0, mcpCutOf))
}

func (s *State) cutLocked(session string) []string {
	if idx, found := s.sessionIndexLocked(session); found {
		return s.Sessions[idx].MCPOff
	}
	return nil
}
