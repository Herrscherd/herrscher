package host

import (
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

type recordedWorkspaces struct {
	store *state.State
}

func (w recordedWorkspaces) Root() string { return w.store.WorkspaceRoot() }

func (w recordedWorkspaces) Folder(name string) (string, bool) {
	root := w.store.WorkspaceRoot()
	if root == "" || !projects.ValidName(name) {
		return "", false
	}
	return projects.RepoDirectory(root, name), true
}

func (w recordedWorkspaces) CheckRepository(project, repository string) error {
	if repository == "" {
		return nil
	}
	known, ok := w.store.FindProject(project)
	if !ok || slices.Contains(known.Repos, repository) {
		return nil
	}
	return &projects.RepoNotInProjectError{Repo: repository, Project: project}
}

func (w recordedWorkspaces) Projects() []worktree.Project {
	recorded := w.store.SnapshotProjects()
	projects := make([]worktree.Project, 0, len(recorded))
	for index := range recorded {
		projects = append(projects, worktree.Project{Name: recorded[index].Name, Repositories: recorded[index].Repos})
	}
	return projects
}

func (w recordedWorkspaces) Occupants() []worktree.Occupant {
	sessions := w.store.SnapshotSessions()
	occupants := make([]worktree.Occupant, 0, len(sessions))
	for index := range sessions {
		sess := &sessions[index]
		if sess.Host != "" {
			continue
		}
		occupants = append(occupants, worktree.Occupant{
			Session:    sess.Name,
			Path:       sess.Worktree,
			Repository: sess.RepoName(),
			Archived:   sess.Archived,
		})
	}
	return occupants
}
