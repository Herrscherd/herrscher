package hostview

import (
	"context"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

// Remotes lists and discards the worktrees the hosts of Placer hold.
type Remotes struct {
	Placer Placer
}

// Names returns the registered hosts in order.
func (r Remotes) Names() []string {
	hosts := r.Placer.Store.SnapshotHosts()
	names := make([]string, 0, len(hosts))
	for index := range hosts {
		names = append(names, hosts[index].Name)
	}
	slices.Sort(names)
	return names
}

// List returns the worktrees of the host name, as its binary writes them.
func (r Remotes) List(ctx context.Context, name string, held worktree.Holdings) ([]byte, error) {
	bounded, cancel := context.WithTimeout(ctx, fleet.AccountsLimit)
	defer cancel()
	host, remote, err := r.Placer.remoteOn(name)
	if err != nil {
		return nil, err
	}
	return remote.ListWorktrees(bounded, repoDirectories(host, held.Projects), held.Occupants)
}

// Discard removes the worktree at path of the host name.
func (r Remotes) Discard(ctx context.Context, name string, held worktree.Holdings, path string, force bool) error {
	host, remote, err := r.Placer.remoteOn(name)
	if err != nil {
		return err
	}
	return remote.Discard(ctx, repoDirectories(host, held.Projects), held.Occupants, path, force)
}

func repoDirectories(host fleet.Host, projectNames []string) []string {
	repos := make([]string, 0, len(projectNames))
	for _, projectName := range projectNames {
		repos = append(repos, projects.RepoDirectory(host.Workspace, projectName))
	}
	return repos
}
