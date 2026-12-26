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

// AgentStatuses lists every status a closed sub-agent can carry.
func AgentStatuses() []AgentStatus {
	return []AgentStatus{AgentReplied, AgentInterrupted, AgentOpen}
}

// ClosedAgent is what a parent session keeps of a sub-agent once that sub-agent is closed.
type ClosedAgent struct {
	Name       string      `json:"name"`
	Status     AgentStatus `json:"status"`
	EndedAt    string      `json:"endedAt"`
	Transcript string      `json:"transcript,omitempty"`
	BusyMs     int         `json:"busyMs,omitempty"`
	Cost       float64     `json:"cost,omitempty"`
	Person     string      `json:"person,omitempty"`
}

// RemoveSessionRecordingClosedAgent drops the session name and, when it has a parent still present, appends agent to that parent's closed sub-agents. Both change in one save and both revert if the save fails. It returns the archived transcripts that no closed sub-agent names any more once the save is written, agent's own archive included when no live parent recorded it.
func (s *State) RemoveSessionRecordingClosedAgent(name string, agent ClosedAgent) ([]string, error) {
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
	s.Sessions = updated
	recorded := false
	if parentIdx, found := s.sessionIndexLocked(parent); found && parent != "" {
		s.Sessions[parentIdx].ClosedAgents = withClosedAgent(s.Sessions[parentIdx].ClosedAgents, agent)
		s.Sessions[parentIdx].PreviousAgentsTotal++
		recorded = true
	} else if parent != "" {
		s.logger().Debug("closed sub-agent has no live parent to record it on", "agent", name, "parent", parent)
	}
	released := releasedTranscripts(previous, s.Sessions)
	if !recorded && agent.Transcript != "" {
		released = append(released, agent.Transcript)
	}
	if err := s.saveOrRevertLocked(func() { s.Sessions = previous }); err != nil {
		return nil, err
	}
	for _, observe := range s.sessionGone {
		observe(name)
	}
	return released, nil
}

func withClosedAgent(previous []ClosedAgent, agent ClosedAgent) []ClosedAgent {
	kept := append(slices.Clone(previous), agent)
	if over := len(kept) - ClosedAgentsLimit; over > 0 {
		kept = kept[over:]
	}
	return kept
}

func releasedTranscripts(before, after []Session) []string {
	named := make(map[string]bool)
	for idx := range after {
		for _, agent := range after[idx].ClosedAgents {
			named[agent.Transcript] = true
		}
	}
	var released []string
	for idx := range before {
		for _, agent := range before[idx].ClosedAgents {
			if agent.Transcript != "" && !named[agent.Transcript] {
				released = append(released, agent.Transcript)
			}
		}
	}
	return released
}
