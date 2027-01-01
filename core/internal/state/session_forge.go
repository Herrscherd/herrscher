package state

import (
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
)

// ForgeSession returns what the session name records about the forge.
func (s *State) ForgeSession(name string) (sessionforge.Session, bool) {
	sess, ok := s.FindSession(name)
	if !ok {
		return sessionforge.Session{}, false
	}
	return s.forgeSessionOf(sess), true
}

// ForgeSessions returns what each session records about the forge.
func (s *State) ForgeSessions() []sessionforge.Session {
	sessions := s.SnapshotSessions()
	out := make([]sessionforge.Session, 0, len(sessions))
	for index := range sessions {
		out = append(out, s.forgeSessionOf(sessions[index]))
	}
	return out
}

func (s *State) forgeSessionOf(sess Session) sessionforge.Session {
	host := sess.Host
	if host == "" {
		host = fleet.Local
	}
	dir := sess.Dir
	if dir == "" {
		dir = sess.Worktree
	}
	sess.AgentReview = s.SettleAgentReview(sess.AgentReview)
	return sessionforge.Session{
		Name:        sess.Name,
		Host:        host,
		Remote:      sess.Host != "",
		Isolated:    sess.Worktree != "" && dir == sess.Worktree,
		Archived:    sess.Archived,
		Dir:         dir,
		PullRequest: sess.PullRequestRecord(),
		Reviewers:   sess.PullRequestReviewers,
		AgentReview: sess.AgentReview,
		Agent:       sess.Agent,
		Delegated:   sess.Parent != "",
	}
}
