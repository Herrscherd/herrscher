package state

import (
	"crypto/rand"
	"fmt"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

// SnapshotProjects returns a copy of the registered projects.
func (s *State) SnapshotProjects() []projects.Project {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cloneProjectsLocked()
}

// FindProject returns a copy of the project named name.
func (s *State) FindProject(name string) (projects.Project, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.projectIndexLocked(name)
	if !ok {
		return projects.Project{}, false
	}
	return s.Projects[idx].Clone(), true
}

// ProjectNameByID returns the name of the project whose stable identifier is id.
func (s *State) ProjectNameByID(projectID string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.projectIndexByIDLocked(projectID)
	if !ok {
		return "", false
	}
	return s.Projects[idx].Name, true
}

// ProjectGoverned reports whether the project named name has members, so its memory is written explicitly only.
func (s *State) ProjectGoverned(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.projectIndexLocked(name)
	return ok && s.Projects[idx].Governed()
}

// AddProject registers project and refuses a name already taken.
func (s *State) AddProject(project projects.Project) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.projectIndexLocked(project.Name); ok {
		return fmt.Errorf("%w: %q", projects.ErrExists, project.Name)
	}
	previous := s.cloneProjectsLocked()
	added := project.Clone()
	if added.ID == "" {
		added.ID = s.newProjectIDLocked()
	}
	s.Projects = append(s.Projects, added)
	return s.saveProjectsLocked(previous)
}

// AddProjectRepo adds repo to project on behalf of actor, who must administer a governed project.
func (s *State) AddProjectRepo(project, repo string, actor authz.Actor) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changeProjectLocked(project, actor, func(target *projects.Project) error {
		return target.AddRepo(repo)
	})
}

// RemoveProjectRepo drops repo from project on behalf of actor, who must administer a governed project.
func (s *State) RemoveProjectRepo(project, repo string, actor authz.Actor) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changeProjectLocked(project, actor, func(target *projects.Project) error {
		return target.RemoveRepo(repo)
	})
}

func (s *State) ensureMonoProjectLocked(name string) {
	if _, ok := s.projectIndexLocked(name); ok {
		return
	}
	s.Projects = append(s.Projects, projects.Project{ID: s.newProjectIDLocked(), Name: name, Repos: []string{name}})
}

// SetSessionProject moves the named session to project and repo in one save and leaves its worktree and directory alone. It reports whether the project changed.
func (s *State) SetSessionProject(name, project, repo string, actor authz.Actor) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return false, fmt.Errorf("%w: %q", errNoSession, name)
	}
	pidx, ok := s.projectIndexLocked(project)
	if !ok {
		return false, projects.Unknown(project)
	}
	if err := s.Projects[pidx].RequireRepo(repo); err != nil {
		return false, err
	}
	if from, found := s.projectOfSessionLocked(s.Sessions[idx]); found {
		if err := s.requireRoleAtLocked(from, actor, projects.RoleWrite); err != nil {
			return false, err
		}
	}
	if err := s.requireRoleAtLocked(pidx, actor, projects.RoleWrite); err != nil {
		return false, err
	}
	previous := s.Sessions[idx]
	next := previous
	next.Project, next.Repo, next.ProjectID = project, repo, s.Projects[pidx].ID
	s.Sessions[idx] = next
	if err := s.saveLocked(); err != nil {
		s.Sessions[idx] = previous
		return false, fmt.Errorf("record the project of %q: %w", name, err)
	}
	return previous.ProjectID != next.ProjectID, nil
}

func (s *State) cloneProjectsLocked() []projects.Project {
	out := make([]projects.Project, 0, len(s.Projects))
	for idx := range s.Projects {
		out = append(out, s.Projects[idx].Clone())
	}
	return out
}

func (s *State) saveProjectsLocked(previous []projects.Project) error {
	if err := s.saveLocked(); err != nil {
		s.Projects = previous
		return fmt.Errorf("record the projects: %w", err)
	}
	return nil
}

func (s *State) projectIndexLocked(name string) (int, bool) {
	for idx := range s.Projects {
		if s.Projects[idx].Name == name {
			return idx, true
		}
	}
	return 0, false
}

func (s *State) projectIDOfLocked(name string) string {
	idx, ok := s.projectIndexLocked(name)
	if !ok {
		return ""
	}
	return s.Projects[idx].ID
}

func (s *State) newProjectIDLocked() string {
	for {
		projectID := "prj_" + rand.Text()
		if !s.projectIDTakenLocked(projectID) {
			return projectID
		}
	}
}

func (s *State) projectIDTakenLocked(projectID string) bool {
	_, taken := s.projectIndexByIDLocked(projectID)
	return taken
}

func (s *State) projectIndexByIDLocked(projectID string) (int, bool) {
	for idx := range s.Projects {
		if s.Projects[idx].ID == projectID {
			return idx, true
		}
	}
	return 0, false
}

func (s *State) projectOfSessionLocked(sess Session) (int, bool) {
	if sess.ProjectID != "" {
		return s.projectIndexByIDLocked(sess.ProjectID)
	}
	return s.projectIndexLocked(sess.Project)
}

// SessionProjectName returns the name of the project a session belongs to, found by its identifier before its recorded name.
func (s *State) SessionProjectName(session string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(session)
	if !ok {
		return ""
	}
	if pidx, found := s.projectOfSessionLocked(s.Sessions[idx]); found {
		return s.Projects[pidx].Name
	}
	return s.Sessions[idx].Project
}

// RepoName returns the repository directory of the session.
func (s Session) RepoName() string {
	return s.Repo
}
