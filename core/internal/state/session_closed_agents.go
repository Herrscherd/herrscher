package state

import "slices"

// ClosedAgentsLimit bounds how many closed sub-agents a parent session keeps, the newest ones.
const ClosedAgentsLimit = 20

// AgentStatus says where a sub-agent's last turn ended when it was closed.
type AgentStatus string

// AgentReplied, AgentInterrupted and AgentOpen are the statuses a closed sub-agent can carry.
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

// RemoveSessionRecordingClosedAgent drops the session name and, when it has a parent still present, appends agent to that parent's closed sub-agents. Both change in one save and both revert if the save fails.
func (s *State) RemoveSessionRecordingClosedAgent(name string, agent ClosedAgent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.Sessions
	updated := make([]Session, 0, len(previous))
	parent := ""
	for idx := range previous {
		if previous[idx].Name == name {
			parent = previous[idx].Parent
			continue
		}
		updated = append(updated, previous[idx])
	}
	if parentIdx := sessionPosition(updated, parent); parentIdx >= 0 {
		updated[parentIdx].ClosedAgents = withClosedAgent(updated[parentIdx].ClosedAgents, agent)
	} else if parent != "" {
		s.logger().Debug("closed sub-agent has no live parent to record it on", "agent", name, "parent", parent)
	}
	s.Sessions = updated
	if err := s.saveLocked(); err != nil {
		s.Sessions = previous
		return err
	}
	for _, observe := range s.sessionGone {
		observe(name)
	}
	return nil
}

func sessionPosition(sessions []Session, name string) int {
	if name == "" {
		return -1
	}
	return slices.IndexFunc(sessions, func(sess Session) bool { return sess.Name == name })
}

func withClosedAgent(previous []ClosedAgent, agent ClosedAgent) []ClosedAgent {
	kept := append(slices.Clone(previous), agent)
	if over := len(kept) - ClosedAgentsLimit; over > 0 {
		kept = kept[over:]
	}
	return kept
}
