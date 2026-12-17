package state

import (
	"fmt"
	"slices"
)

// AttachSessionProject gives the named session its project, repository, worktree and base in one save, and clears
// its scratch flag. It requires the write role on the project and returns the record it replaced, so a caller can
// restore it with RestoreSession when the attach cannot be completed.
func (s *State) AttachSessionProject(name, project, repo, path, base string, actor Actor) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return Session{}, fmt.Errorf("%w: %q", errNoSession, name)
	}
	pidx, ok := s.projectIndexLocked(project)
	if !ok {
		return Session{}, fmt.Errorf("%w: %q", ErrNoProject, project)
	}
	if !slices.Contains(s.Projects[pidx].Repos, repo) {
		return Session{}, fmt.Errorf("%w: %q in %q", ErrRepoNotInProject, repo, project)
	}
	if err := s.requireRoleAtLocked(pidx, actor, ProjectRoleWrite); err != nil {
		return Session{}, err
	}
	previous := s.Sessions[idx]
	next := previous
	next.Project, next.Repo, next.ProjectID = project, repo, s.Projects[pidx].ID
	next.Worktree, next.Dir, next.Base, next.Scratch = path, path, base, false
	s.Sessions[idx] = next
	if err := s.saveLocked(); err != nil {
		s.Sessions[idx] = previous
		return Session{}, fmt.Errorf("record the project of %q: %w", name, err)
	}
	return previous, nil
}

// RestoreSession puts back a session record that AttachSessionProject or another setter replaced, in one save.
func (s *State) RestoreSession(previous Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(previous.Name)
	if !ok {
		return fmt.Errorf("%w: %q", errNoSession, previous.Name)
	}
	current := s.Sessions[idx]
	s.Sessions[idx] = previous
	if err := s.saveLocked(); err != nil {
		s.Sessions[idx] = current
		return fmt.Errorf("restore %q: %w", previous.Name, err)
	}
	return nil
}
