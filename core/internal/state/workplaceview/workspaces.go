package workplaceview

import (
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

// Workspaces gives the projects of Store and the folders their sessions work in.
type Workspaces struct {
	Store *state.State
}

// Root returns the folder the projects stand in, empty when none is chosen.
func (w Workspaces) Root() string {
	return w.Store.WorkspaceRoot()
}

// Folder returns where the project named name stands, when name can name one and a workspace is chosen.
func (w Workspaces) Folder(name string) (string, bool) {
	root := w.Store.WorkspaceRoot()
	if root == "" || !projects.ValidName(name) {
		return "", false
	}
	return projects.RepoDirectory(root, name), true
}

// CheckRepository refuses a repository that a registered project does not hold.
func (w Workspaces) CheckRepository(project, repository string) error {
	if repository == "" {
		return nil
	}
	known, ok := w.Store.FindProject(project)
	if !ok || slices.Contains(known.Repos, repository) {
		return nil
	}
	return &projects.RepoNotInProjectError{Repo: repository, Project: project}
}

// Projects returns the registered projects with their repositories.
func (w Workspaces) Projects() []worktree.Project {
	recorded := w.Store.SnapshotProjects()
	listed := make([]worktree.Project, 0, len(recorded))
	for index := range recorded {
		listed = append(listed, worktree.Project{Name: recorded[index].Name, Repositories: recorded[index].Repos})
	}
	return listed
}

// Occupants returns the folder each session works in, with the machine it is on.
func (w Workspaces) Occupants() []worktree.Occupant {
	sessions := w.Store.SnapshotSessions()
	occupants := make([]worktree.Occupant, 0, len(sessions))
	for index := range sessions {
		sess := &sessions[index]
		occupants = append(occupants, worktree.Occupant{
			Session:    sess.Name,
			Path:       sess.Worktree,
			Repository: sess.RepoName(),
			Archived:   sess.Archived,
			Host:       sess.Host,
		})
	}
	return occupants
}
