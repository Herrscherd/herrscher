package sessioncmd

import (
	"context"
	"errors"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/state/workplaceview"
)

var errNoSuchHost = errors.New("this test knows no such host")

type remoteHosts interface {
	sessionstore.Hosts
	sessionstore.HostChecker
	workplaceview.Hosts
	provision.Hosts
}

type unknownHosts struct{}

func (unknownHosts) Ready(context.Context, string) (*state.HostSlot, error) {
	return nil, errNoSuchHost
}

func (unknownHosts) ReadyForSession(context.Context, string, string, string) (*state.HostSlot, error) {
	return nil, errNoSuchHost
}

func (unknownHosts) CheckProject(string, string) error { return errNoSuchHost }

func (unknownHosts) Worktrees(string) (workplaceview.Worktrees, error) { return nil, errNoSuchHost }

func (unknownHosts) Workspace(string) (string, error) { return "", errNoSuchHost }

func (unknownHosts) EnsureProject(context.Context, string, string, string) error {
	return errNoSuchHost
}

func (unknownHosts) Materialize(context.Context, string, agent.Agent, string) error {
	return errNoSuchHost
}

func (unknownHosts) MaterializeMCP(context.Context, string, string, agent.MCPSelection, string) error {
	return errNoSuchHost
}

type hostsByName struct {
	remoteHosts

	st    *state.State
	local workplaceview.Worktrees
}

func (w *hostsByName) Ready(ctx context.Context, name string) (*state.HostSlot, error) {
	if name == "" {
		return state.NoHostSlot(), nil
	}
	return w.remoteHosts.Ready(ctx, name)
}

func (w *hostsByName) ReadyForSession(ctx context.Context, name, session, project string) (*state.HostSlot, error) {
	if name == "" {
		return state.NoHostSlot(), nil
	}
	return w.remoteHosts.ReadyForSession(ctx, name, session, project)
}

func (w *hostsByName) CheckProject(name, project string) error {
	if name == "" {
		return nil
	}
	return w.remoteHosts.CheckProject(name, project)
}

func (w *hostsByName) Worktrees(name string) (workplaceview.Worktrees, error) {
	if name == "" {
		return w.local, nil
	}
	return w.remoteHosts.Worktrees(name)
}

func (w *hostsByName) Workspace(name string) (string, error) {
	if name == "" {
		return w.st.WorkspaceRoot(), nil
	}
	return w.remoteHosts.Workspace(name)
}

func (w *hostsByName) EnsureProject(ctx context.Context, name, project, directory string) error {
	if name == "" {
		return nil
	}
	return w.remoteHosts.EnsureProject(ctx, name, project, directory)
}
