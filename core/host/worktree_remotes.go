package host

import (
	"context"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type hostRemotes struct {
	placer hostPlacer
	store  *state.State
}

func (r hostRemotes) Names() []string {
	hosts := r.store.SnapshotHosts()
	names := make([]string, 0, len(hosts))
	for _, host := range hosts {
		names = append(names, host.Name)
	}
	slices.Sort(names)
	return names
}

func (r hostRemotes) List(ctx context.Context, name string, projectNames []string) ([]byte, error) {
	host, remote, err := r.placer.remoteOn(name)
	if err != nil {
		return nil, err
	}
	repos := make([]string, 0, len(projectNames))
	for _, projectName := range projectNames {
		repos = append(repos, projects.RepoDirectory(host.Workspace, projectName))
	}
	return remote.ListWorktrees(ctx, repos)
}

func (r hostRemotes) RemoveAt(ctx context.Context, name, repo, path string, force bool) error {
	_, remote, err := r.placer.remoteOn(name)
	if err != nil {
		return err
	}
	return remote.RemoveAt(ctx, repo, path, force)
}
