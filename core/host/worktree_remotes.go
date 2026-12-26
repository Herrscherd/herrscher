package host

import (
	"context"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

type hostRemotes struct {
	placer hostPlacer
	store  *state.State
}

func (r hostRemotes) Names() []string {
	hosts := r.store.SnapshotHosts()
	names := make([]string, 0, len(hosts))
	for index := range hosts {
		names = append(names, hosts[index].Name)
	}
	slices.Sort(names)
	return names
}

func (r hostRemotes) List(ctx context.Context, name string, held worktree.Holdings) ([]byte, error) {
	bounded, cancel := context.WithTimeout(ctx, fleet.AccountsLimit)
	defer cancel()
	host, remote, err := r.placer.remoteOn(name)
	if err != nil {
		return nil, err
	}
	return remote.ListWorktrees(bounded, repoDirectories(host, held.Projects), held.Occupants)
}

func (r hostRemotes) Discard(ctx context.Context, name string, held worktree.Holdings, path string, force bool) error {
	host, remote, err := r.placer.remoteOn(name)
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
