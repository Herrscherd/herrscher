package worktree

import (
	"context"
	"slices"
)

// Remotes reaches the declared hosts and the worktrees they hold.
type Remotes interface {
	Names() []string
	List(ctx context.Context, host string, held Holdings) ([]byte, error)
	Discard(ctx context.Context, host string, held Holdings, path string, force bool) error
}

// Holdings is what a host reads its worktrees with: the repositories of the projects of this machine, and the sessions
// of this machine placed on the host.
type Holdings struct {
	Projects  []string
	Occupants []Occupant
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

// OccupantsOn returns the sessions of this machine placed on host, as the host reads them.
func (i *Inventory) OccupantsOn(host string) []Occupant {
	var placed []Occupant
	for _, occupant := range i.workspaces.Occupants() {
		if occupant.Host == host {
			placed = append(placed, Occupant{Session: occupant.Session, Path: occupant.Path, Archived: occupant.Archived})
		}
	}
	return placed
}
