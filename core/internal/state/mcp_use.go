package state

import (
	"fmt"
	"slices"
)

const maxMCPParentDepth = 64

// MCPUseCapture is the state of the MCP sets at one moment, agents without a declared set included, to be put back exactly.
type MCPUseCapture struct {
	agents   map[string][]string
	defaults []string
	cuts     map[string][]string
}

func (s *State) snapshotMCPUse() MCPUseCapture {
	cuts := make(map[string][]string, len(s.Sessions))
	for idx := range s.Sessions {
		cuts[s.Sessions[idx].Name] = slices.Clone(s.Sessions[idx].MCPOff)
	}
	return MCPUseCapture{
		agents:   cloneAgentUse(s.MCPAgentUse),
		defaults: slices.Clone(s.MCPDefaultUse),
		cuts:     cuts,
	}
}

func (s *State) restoreMCPUse(previous MCPUseCapture) {
	s.MCPAgentUse = cloneAgentUse(previous.agents)
	s.MCPDefaultUse = slices.Clone(previous.defaults)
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

func cloneAgentUse(uses map[string][]string) map[string][]string {
	if uses == nil {
		return nil
	}
	cloned := make(map[string][]string, len(uses))
	for agentName := range uses {
		cloned[agentName] = slices.Clone(uses[agentName])
	}
	return cloned
}

func (s *State) pruneMCPUse(name string) {
	for agentName := range s.MCPAgentUse {
		s.MCPAgentUse[agentName] = withoutName(s.MCPAgentUse[agentName], name)
	}
	s.MCPDefaultUse = withoutName(s.MCPDefaultUse, name)
	for idx := range s.Sessions {
		s.Sessions[idx].MCPOff = withoutName(s.Sessions[idx].MCPOff, name)
	}
}

func withoutName(names []string, name string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(listed string) bool { return listed == name })
}

func withName(names []string, name string) []string {
	if slices.Contains(names, name) {
		return slices.Clone(names)
	}
	return append(slices.Clone(names), name)
}

func (s *State) registeredLocked(name string) bool {
	return slices.ContainsFunc(s.MCPServers, func(server MCPServer) bool { return server.Name == name })
}

// SetMCPAgentUse adds server to the set of agent agentName, or removes it.
func (s *State) SetMCPAgentUse(agentName, server string, use bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.registeredLocked(server) {
		return fmt.Errorf("%w: %q", ErrUnknownMCPServer, server)
	}
	previous := s.snapshotMCPUse()
	if s.MCPAgentUse == nil {
		s.MCPAgentUse = make(map[string][]string)
	}
	current := s.MCPAgentUse[agentName]
	if current == nil {
		current = []string{}
	}
	if use {
		s.MCPAgentUse[agentName] = withName(current, server)
	} else {
		s.MCPAgentUse[agentName] = withoutName(current, server)
	}
	if err := s.saveLocked(); err != nil {
		s.restoreMCPUse(previous)
		return err
	}
	return nil
}

// SetMCPDefaultUse adds server to the default set, which every session without an agent uses, or removes it.
func (s *State) SetMCPDefaultUse(server string, use bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.registeredLocked(server) {
		return fmt.Errorf("%w: %q", ErrUnknownMCPServer, server)
	}
	previous := s.snapshotMCPUse()
	if use {
		s.MCPDefaultUse = withName(s.MCPDefaultUse, server)
	} else {
		s.MCPDefaultUse = withoutName(s.MCPDefaultUse, server)
	}
	if err := s.saveLocked(); err != nil {
		s.restoreMCPUse(previous)
		return err
	}
	return nil
}

// SetSessionMCPCut cuts server for the session named session, or lets it back in. The agent's set is left as it is.
func (s *State) SetSessionMCPCut(session, server string, cut bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.registeredLocked(server) {
		return fmt.Errorf("%w: %q", ErrUnknownMCPServer, server)
	}
	idx, found := s.sessionIndexLocked(session)
	if !found {
		return fmt.Errorf("%w: %q", errNoSession, session)
	}
	previous := s.snapshotMCPUse()
	if cut {
		s.Sessions[idx].MCPOff = withName(s.Sessions[idx].MCPOff, server)
	} else {
		s.Sessions[idx].MCPOff = withoutName(s.Sessions[idx].MCPOff, server)
	}
	if err := s.saveLocked(); err != nil {
		s.restoreMCPUse(previous)
		return err
	}
	return nil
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
	return cloneAgentUse(s.MCPAgentUse), slices.Clone(s.MCPDefaultUse)
}

// MCPListing is the registry with the sets that decide its use, read together.
type MCPListing struct {
	Servers  []MCPServer
	AgentUse map[string][]string
	Defaults []string
}

// MCPListingSnapshot returns the registry sorted by name with the agents' sets and the default set, all read under one lock so a listing never mixes two states.
func (s *State) MCPListingSnapshot() MCPListing {
	s.mu.Lock()
	defer s.mu.Unlock()
	return MCPListing{
		Servers:  s.sortedMCPServersLocked(),
		AgentUse: cloneAgentUse(s.MCPAgentUse),
		Defaults: slices.Clone(s.MCPDefaultUse),
	}
}

// ActiveMCPNames returns the names of the registered servers a session keeps, before the global switch is applied.
func (s *State) ActiveMCPNames(agentName, parent, session string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var cut []string
	if idx, found := s.sessionIndexLocked(session); found {
		cut = s.Sessions[idx].MCPOff
	}
	return s.activeLocked(agentName, parent, cut, 0)
}

func (s *State) activeLocked(agentName, parent string, cut []string, depth int) []string {
	names := s.inheritedLocked(agentName, parent, depth)
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return slices.Contains(cut, name) })
}

func (s *State) inheritedLocked(agentName, parent string, depth int) []string {
	if declared, ok := s.MCPAgentUse[agentName]; agentName != "" && ok {
		return declared
	}
	idx, found := s.sessionIndexLocked(parent)
	if found && depth < maxMCPParentDepth {
		return s.activeLocked(s.Sessions[idx].Agent, s.Sessions[idx].Parent, s.Sessions[idx].MCPOff, depth+1)
	}
	if agentName == "" {
		return s.MCPDefaultUse
	}
	return nil
}
