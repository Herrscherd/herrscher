package host

import (
	"context"
	"os"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/projects/projectscmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type projectHost struct {
	messages *clitext.Messages
	lang     languageSource
	store    *state.State
	writes   *inflight.Writes
}

func newProjects(host projectHost) *projects.Projects {
	return projects.New(projects.Needs{
		Store:      host.store,
		Acting:     host.acting,
		CheckedOut: host.checkedOut,
		Save:       host.save,
		Now:        time.Now,
	})
}

func mountProjects(reg *cli.Registry, host projectHost) error {
	return projectscmd.Mount(reg, projectscmd.Needs{
		Messages: host.messages,
		Language: host.lang,
		Projects: newProjects(host),
	})
}

func (h projectHost) acting(ctx context.Context) (authz.Actor, error) {
	return h.store.ActorOfPrincipal(contracts.PrincipalFrom(ctx))
}

func (h projectHost) checkedOut(repo string) bool {
	info, err := os.Stat(projects.RepoDirectory(h.store.WorkspaceRoot(), repo))
	return err == nil && info.IsDir()
}

func (h projectHost) save(write func() error) error {
	end := h.writes.Begin()
	defer end()
	return write()
}
