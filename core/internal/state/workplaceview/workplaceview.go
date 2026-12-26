// Package workplaceview gives the machines, the registered projects and the recorded folders as the folders of the sessions are placed from them.
package workplaceview

import (
	"context"
	"log/slog"

	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

// Projects reads the projects of Store. Log takes the start of a working copy that could not be brought up to date.
type Projects struct {
	Store *state.State
	Log   *slog.Logger
}

// Named reports whether name can name a project.
func (p Projects) Named(name string) bool {
	return projects.ValidName(name)
}

// Repository returns the repository a session of project works on. A project that is not registered yet has one, of its own name.
func (p Projects) Repository(project, asked string) (string, error) {
	registered, found := p.Store.FindProject(project)
	switch {
	case found:
		return registered.Repository(asked)
	case asked == "" || asked == project:
		return project, nil
	}
	return "", &projects.RepoNotInProjectError{Repo: asked, Project: project}
}

// StartBase returns the ref a new working copy of project starts from, empty when its rules start it from where the repository stands.
func (p Projects) StartBase(ctx context.Context, project, directory string) string {
	if p.Store.ProjectWorktreeRules(project).BaseRule() != worktreerules.BaseOrigin {
		return ""
	}
	base, err := worktree.OriginStart(ctx, directory)
	if err != nil {
		p.Log.Warn("default branch of the project not fetched, the worktree starts from its last known base or HEAD", "project", project, "base", base, "err", err)
	}
	return base
}

// Sessions reads the folders the sessions of Store record.
type Sessions struct {
	Store *state.State
}

// Holding returns another session than session that records path on host.
func (s Sessions) Holding(session, host, path string) (workplace.Holder, bool) {
	wanted := worktree.Placement{Host: host, Path: path}
	recorded := s.Store.SnapshotSessions()
	for idx := range recorded {
		if recorded[idx].Name != session && wanted.Same(worktree.Placement{Host: recorded[idx].Host, Path: recorded[idx].Worktree}) {
			return workplace.Holder{Session: recorded[idx].Name, Folder: recorded[idx].Worktree}, true
		}
	}
	return workplace.Holder{}, false
}

// File returns the file that records the sessions.
func (s Sessions) File() string {
	return s.Store.Path()
}
