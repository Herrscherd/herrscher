package state

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

// SetProjectWorktreeRules applies update to the worktree rules of project on behalf of actor, who must administer it.
func (s *State) SetProjectWorktreeRules(project string, update worktreerules.Update, actor authz.Actor, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changeProjectLocked(project, actor, func(target *projects.Project) error {
		return target.SetWorktreeRules(update, actor, now)
	})
}

// SessionWorktreeRules returns the worktree rules of the project the session belongs to, and the defaults when it has none.
func (s *State) SessionWorktreeRules(session string) worktreerules.Rules {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(session)
	if !ok {
		return worktreerules.Rules{}
	}
	pidx, found := s.projectOfSessionLocked(s.Sessions[idx])
	if !found {
		return worktreerules.Rules{}
	}
	return s.Projects[pidx].Worktree.Clone()
}

// ProjectWorktreeRules returns the worktree rules of the project, and the defaults when it has none.
func (s *State) ProjectWorktreeRules(project string) worktreerules.Rules {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.projectIndexLocked(project)
	if !ok {
		return worktreerules.Rules{}
	}
	return s.Projects[idx].Worktree.Clone()
}
