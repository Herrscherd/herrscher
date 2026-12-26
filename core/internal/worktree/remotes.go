package worktree

import (
	"context"
	"slices"
)

// Remotes reaches the declared hosts and the worktrees they hold.
type Remotes interface {
	Names() []string
	List(ctx context.Context, host string, projects []string) ([]byte, error)
	RemoveAt(ctx context.Context, host, repo, path string, force bool) error
}

// DeleteOnHost removes the worktree at path on host, refusing what a local removal refuses.
func (i *Inventory) DeleteOnHost(ctx context.Context, remotes Remotes, host, path string, force bool) error {
	if session, held := i.heldOn(host, path); held {
		return refuse(RefusedOccupied, session)
	}
	return remotes.RemoveAt(ctx, host, repositoryOfSessionPath(path), path, force)
}

// SessionOn returns the session of this machine holding the worktree at path on host.
func (i *Inventory) SessionOn(host, path string) (string, bool) {
	return i.heldOn(host, path)
}

// ProjectNames returns the sorted, distinct names of the projects and repositories of the workspace.
func (i *Inventory) ProjectNames() []string {
	var names []string
	for _, project := range i.workspaces.Projects() {
		names = slices.Concat(names, []string{project.Name}, project.Repositories)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func (i *Inventory) heldOn(host, path string) (string, bool) {
	wanted := Placement{Host: host, Path: path}
	for _, occupant := range i.workspaces.Occupants() {
		if !occupant.holdsOn(host) {
			continue
		}
		if (Placement{Host: occupant.Host, Path: occupant.Path}).Same(wanted) {
			return occupant.Session, true
		}
	}
	return "", false
}
