package state

import (
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/localreview"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

// RenameAgent gives the agent called name the new name newName in the daemon state: its sessions, archived ones included, its schedules and its MCP and skill sets. It saves once, and a failed save puts everything back as it was.
func (s *State) RenameAgent(name, newName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previousSessions, previousSchedules := s.Sessions, s.Schedules
	previousMCP, previousSkills := s.MCPAgentUse, s.SkillAgentUse
	s.Sessions = renamedSessions(s.Sessions, name, newName)
	s.Schedules = renamedSchedules(s.Schedules, name, newName)
	s.MCPAgentUse = renamedAgentKey(s.MCPAgentUse, name, newName)
	s.SkillAgentUse = renamedAgentKey(s.SkillAgentUse, name, newName)
	err := s.saveOrRevertLocked(func() {
		s.Sessions, s.Schedules = previousSessions, previousSchedules
		s.MCPAgentUse, s.SkillAgentUse = previousMCP, previousSkills
	})
	if err != nil {
		return err
	}
	for _, observe := range s.agentRenamed {
		observe(name, newName)
	}
	return nil
}

func renamedSessions(sessions []Session, name, newName string) []Session {
	renamed := slices.Clone(sessions)
	for idx := range renamed {
		renameSessionAgent(&renamed[idx], name, newName)
	}
	return renamed
}

func renameSessionAgent(session *Session, name, newName string) {
	ownsComments := session.Agent == name
	if session.Agent == name {
		session.Agent = newName
	}
	if session.MemoryAgent == name {
		session.MemoryAgent = newName
	}
	if review := session.AgentReview; review != nil && review.Agent == name {
		renamed := *review
		renamed.Agent = newName
		session.AgentReview = &renamed
	}
	if ownsComments {
		session.LineComments = renamedAgentComments(session.LineComments, name, newName)
	}
}

func renamedAgentComments(comments []localreview.Comment, name, newName string) []localreview.Comment {
	renamed := slices.Clone(comments)
	for idx := range renamed {
		renamed[idx].Author = renamedAgentAuthor(renamed[idx].Author, renamed[idx].ByAgent, name, newName)
		renamed[idx].Replies = renamedAgentReplies(renamed[idx].Replies, name, newName)
	}
	return renamed
}

func renamedAgentReplies(replies []localreview.Reply, name, newName string) []localreview.Reply {
	renamed := slices.Clone(replies)
	for idx := range renamed {
		renamed[idx].Author = renamedAgentAuthor(renamed[idx].Author, renamed[idx].ByAgent, name, newName)
	}
	return renamed
}

func renamedAgentAuthor(author string, byAgent bool, name, newName string) string {
	if byAgent && author == name {
		return newName
	}
	return author
}

func renamedSchedules(schedules []schedule.Schedule, name, newName string) []schedule.Schedule {
	renamed := slices.Clone(schedules)
	for idx := range renamed {
		if renamed[idx].Agent == name {
			renamed[idx].Agent = newName
		}
	}
	return renamed
}

func renamedAgentKey[Use any](uses map[string][]Use, name, newName string) map[string][]Use {
	if uses == nil {
		return nil
	}
	renamed := make(map[string][]Use, len(uses))
	for agent, entries := range uses {
		if agent != name && agent != newName {
			renamed[agent] = entries
		}
	}
	if entries, found := uses[name]; found {
		renamed[newName] = slices.Clone(entries)
	}
	return renamed
}
