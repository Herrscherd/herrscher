package state

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

// ErrSessionHasProject reports an attach aimed at a session that already belongs to a project.
var ErrSessionHasProject = errors.New("the session already belongs to a project")

// SessionHasProjectError names the session and the project it already belongs to.
type SessionHasProjectError struct {
	Session string
	Project string
}

// Error names the session and the project it already belongs to.
func (e *SessionHasProjectError) Error() string {
	return fmt.Sprintf("%s: %q in %q", ErrSessionHasProject, e.Session, e.Project)
}

// Is matches ErrSessionHasProject, so callers can test the sentinel without the project.
func (e *SessionHasProjectError) Is(target error) bool {
	return target == ErrSessionHasProject
}

// AttachSessionProject gives the named session its project, repository, worktree and base in one save, and clears
// its scratch flag. It requires the write role on the project and returns the record it replaced, so a caller can
// restore it with RestoreSession when the attach cannot be completed.
func (s *State) AttachSessionProject(name, project, repo, path, base string, actor authz.Actor) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return Session{}, fmt.Errorf("%w: %q", errNoSession, name)
	}
	if current := s.Sessions[idx].Project; current != "" {
		return Session{}, &SessionHasProjectError{Session: name, Project: current}
	}
	pidx, ok := s.projectIndexLocked(project)
	if !ok {
		return Session{}, fmt.Errorf("%w: %q", projects.ErrUnknown, project)
	}
	if !slices.Contains(s.Projects[pidx].Repos, repo) {
		return Session{}, fmt.Errorf("%w: %q in %q", projects.ErrRepoNotInProject, repo, project)
	}
	if err := s.requireRoleAtLocked(pidx, actor, projects.RoleWrite); err != nil {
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
