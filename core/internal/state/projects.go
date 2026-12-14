package state

import (
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
)

var (
	// ErrProjectExists reports an add of a project name that is already registered.
	ErrProjectExists = errors.New("the project already exists")
	// ErrNoProject reports a reference to a project that is not registered.
	ErrNoProject = errors.New("no such project")
	// ErrRepoListed reports an add of a repository the project already holds.
	ErrRepoListed = errors.New("the repository is already in the project")
	// ErrRepoNotListed reports a removal of a repository the project does not hold.
	ErrRepoNotListed = errors.New("the repository is not in the project")
	// ErrRepoNotInProject reports a session move to a repository the target project does not hold.
	ErrRepoNotInProject = errors.New("the repository is not in the project")
)

// Project is a named group of repository directories under the workspace root. A project with no member is open to everyone, as before members existed.
type Project struct {
	ID          string           `json:"id,omitempty"`
	Name        string           `json:"name"`
	Repos       []string         `json:"repos"`
	Members     []ProjectMember  `json:"members,omitempty"`
	Hosts       []string         `json:"hosts,omitempty"`
	Visibility  Visibility       `json:"visibility,omitempty"`
	Connections []string         `json:"connections,omitempty"`
	Elements    []ProjectElement `json:"elements,omitempty"`
	Journal     []ProjectChange  `json:"journal,omitempty"`
}

func (project Project) governed() bool {
	return len(project.Members) > 0
}

// SnapshotProjects returns a copy of the registered projects.
func (s *State) SnapshotProjects() []Project {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cloneProjectsLocked()
}

// FindProject returns a copy of the project named name.
func (s *State) FindProject(name string) (Project, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.projectIndexLocked(name)
	if !ok {
		return Project{}, false
	}
	return cloneProject(s.Projects[idx]), true
}

// ProjectGoverned reports whether the project named name has members, so its memory is written explicitly only.
func (s *State) ProjectGoverned(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.projectIndexLocked(name)
	return ok && s.Projects[idx].governed()
}

// AddProject registers project and refuses a name already taken.
func (s *State) AddProject(project Project) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.projectIndexLocked(project.Name); ok {
		return fmt.Errorf("%w: %q", ErrProjectExists, project.Name)
	}
	previous := s.cloneProjectsLocked()
	added := cloneProject(project)
	if added.ID == "" {
		added.ID = s.newProjectIDLocked()
	}
	s.Projects = append(s.Projects, added)
	return s.saveProjectsLocked(previous)
}

// AddProjectRepo adds repo to project on behalf of actor, who must administer a governed project.
func (s *State) AddProjectRepo(project, repo string, actor Actor) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changeProjectLocked(project, actor, func(target *Project) error {
		if slices.Contains(target.Repos, repo) {
			return fmt.Errorf("%w: %q in %q", ErrRepoListed, repo, project)
		}
		target.Repos = append(target.Repos, repo)
		return nil
	})
}

// RemoveProjectRepo drops repo from project on behalf of actor, who must administer a governed project.
func (s *State) RemoveProjectRepo(project, repo string, actor Actor) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changeProjectLocked(project, actor, func(target *Project) error {
		position := slices.Index(target.Repos, repo)
		if position < 0 {
			return fmt.Errorf("%w: %q from %q", ErrRepoNotListed, repo, project)
		}
		target.Repos = slices.Delete(target.Repos, position, position+1)
		return nil
	})
}

// EnsureMonoProject adds a project name holding only the repository name, unless name is already a project.
func (s *State) EnsureMonoProject(name string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.projectIndexLocked(name); ok {
		return false, nil
	}
	previous := s.cloneProjectsLocked()
	s.Projects = append(s.Projects, Project{ID: s.newProjectIDLocked(), Name: name, Repos: []string{name}})
	if err := s.saveProjectsLocked(previous); err != nil {
		return false, err
	}
	return true, nil
}

// SetSessionProject moves the named session to project and repo in one save and leaves its worktree and directory alone. It reports whether the project changed.
func (s *State) SetSessionProject(name, project, repo string, actor Actor) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return false, fmt.Errorf("%w: %q", errNoSession, name)
	}
	pidx, ok := s.projectIndexLocked(project)
	if !ok {
		return false, fmt.Errorf("%w: %q", ErrNoProject, project)
	}
	if !slices.Contains(s.Projects[pidx].Repos, repo) {
		return false, fmt.Errorf("%w: %q in %q", ErrRepoNotInProject, repo, project)
	}
	if from, found := s.projectOfSessionLocked(s.Sessions[idx]); found {
		if err := s.requireRoleAtLocked(from, actor, ProjectRoleWrite); err != nil {
			return false, err
		}
	}
	if err := s.requireRoleAtLocked(pidx, actor, ProjectRoleWrite); err != nil {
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

func (s *State) cloneProjectsLocked() []Project {
	out := make([]Project, 0, len(s.Projects))
	for idx := range s.Projects {
		out = append(out, cloneProject(s.Projects[idx]))
	}
	return out
}

func (s *State) saveProjectsLocked(previous []Project) error {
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

func (s *State) ensureProjectsLocked() bool {
	adopted := s.adoptSessionProjectsLocked()
	named := s.assignProjectIDsLocked()
	linked := s.linkSessionProjectIDsLocked()
	memory := s.linkMemoryProjectIDsLocked()
	words := s.renameLegacyWordsLocked()
	return adopted || named || linked || memory || words
}

func (s *State) adoptSessionProjectsLocked() bool {
	dirty := false
	for idx := range s.Sessions {
		sess := &s.Sessions[idx]
		if sess.Project == "" {
			continue
		}
		if sess.Repo == "" {
			sess.Repo = sess.Project
			dirty = true
		}
		if _, ok := s.projectIndexLocked(sess.Project); !ok {
			s.Projects = append(s.Projects, Project{Name: sess.Project, Repos: []string{sess.Project}})
			dirty = true
		}
	}
	return dirty
}

func (s *State) assignProjectIDsLocked() bool {
	dirty := false
	for idx := range s.Projects {
		if s.Projects[idx].ID == "" {
			s.Projects[idx].ID = s.newProjectIDLocked()
			dirty = true
		}
	}
	return dirty
}

func (s *State) linkSessionProjectIDsLocked() bool {
	dirty := false
	for idx := range s.Sessions {
		sess := &s.Sessions[idx]
		if sess.ProjectID != "" {
			continue
		}
		if id := s.projectIDOfLocked(sess.Project); id != "" {
			sess.ProjectID = id
			dirty = true
		}
	}
	return dirty
}

func (s *State) linkMemoryProjectIDsLocked() bool {
	dirty := false
	for idx := range s.Sessions {
		sess := &s.Sessions[idx]
		if sess.MemoryProjectID != "" || sess.MemoryProject == "" {
			continue
		}
		if id := s.projectIDOfLocked(sess.MemoryProject); id != "" {
			sess.MemoryProjectID = id
			dirty = true
		}
	}
	return dirty
}

func cloneProject(project Project) Project {
	return Project{
		ID:          project.ID,
		Name:        project.Name,
		Repos:       append([]string(nil), project.Repos...),
		Members:     append([]ProjectMember(nil), project.Members...),
		Hosts:       append([]string(nil), project.Hosts...),
		Visibility:  project.Visibility,
		Connections: append([]string(nil), project.Connections...),
		Elements:    append([]ProjectElement(nil), project.Elements...),
		Journal:     append([]ProjectChange(nil), project.Journal...),
	}
}

// RepoName returns the repository directory of the session, falling back to its project for sessions created before repositories.
func (s Session) RepoName() string {
	if s.Repo != "" {
		return s.Repo
	}
	return s.Project
}
