package state

import (
	"fmt"
	"slices"
)

// ClosedAgentsLimit bounds how many closed sub-agents a parent session keeps, the newest ones.
const ClosedAgentsLimit = 20

// AgentStatus says where a sub-agent's last turn ended when it was closed.
type AgentStatus string

const (
	AgentReplied     AgentStatus = "replied"
	AgentInterrupted AgentStatus = "interrupted"
	AgentOpen        AgentStatus = "open"
)

// ClosedAgent is what a parent session keeps of a sub-agent once that sub-agent is closed.
type ClosedAgent struct {
	Name    string      `json:"name"`
	Status  AgentStatus `json:"status"`
	EndedAt string      `json:"endedAt"`
	BusyMs  int         `json:"busyMs,omitempty"`
	Cost    float64     `json:"cost,omitempty"`
}

// RecordClosedAgent appends agent to the closed sub-agents of the parent session, dropping the oldest beyond ClosedAgentsLimit, and persists it.
func (s *State) RecordClosedAgent(parent string, agent ClosedAgent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(parent)
	if !ok {
		return fmt.Errorf("%w: %q", errNoSession, parent)
	}
	sess := &s.Sessions[idx]
	previous := sess.ClosedAgents
	kept := append(slices.Clone(previous), agent)
	if over := len(kept) - ClosedAgentsLimit; over > 0 {
		kept = kept[over:]
	}
	sess.ClosedAgents = kept
	if err := s.saveLocked(); err != nil {
		sess.ClosedAgents = previous
		return err
	}
	return nil
}
