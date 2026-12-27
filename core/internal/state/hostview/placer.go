// Package hostview gives the registered hosts as sessions are placed on them, listed there and moved between them.
package hostview

import (
	"context"
	"path/filepath"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/shipment"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/session/account"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/state/workplaceview"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

const pollInterval = 5 * time.Second

// Placer places sessions on the hosts Store records, the empty name being this machine. Remote opens the worktrees of a host from its transport and the path of its binary.
type Placer struct {
	Store      *state.State
	Placement  *fleet.Placement
	Local      *worktree.Worktreer
	Remote     func(transport runner.SSH, bin string) *worktree.Remote
	Workspaces agent.Workspaces
	Profiles   sessionstore.Profiles
}

// NewPlacement admits work on the hosts store records, reached through dialer and compared with the build sourceVersion names.
func NewPlacement(store *state.State, dialer fleet.Dialer, sourceVersion func() string) *fleet.Placement {
	return fleet.NewPlacement(fleet.PlacementNeeds{
		Hosts:     store,
		Connect:   dialer.SSH,
		Verify:    runner.VerifyBinaryOver,
		Version:   sourceVersion,
		LocalCopy: LocalCopyIn(store),
		WaitLimit: lifecycle.RoomWait,
		Poll:      pollInterval,
	})
}

// LocalCopyIn returns where the workspace of store holds its copy of a repository.
func LocalCopyIn(store *state.State) func(repo string) string {
	return func(repo string) string { return filepath.Join(store.WorkspaceRoot(), filepath.Base(repo)) }
}

func (p Placer) remoteOn(name string) (fleet.Host, *worktree.Remote, error) {
	host, transport, err := p.Placement.Reach(name)
	if err != nil {
		return fleet.Host{}, nil, err
	}
	return host, p.Remote(transport, host.Bin), nil
}

func (p Placer) takeSlot(admit func(reserve fleet.Reserve) error) (*state.HostSlot, error) {
	var slot *state.HostSlot
	err := admit(func(host fleet.Host) error {
		taken, reserveErr := p.Store.ReserveHostSlot(host.Name, host.MaxSessions)
		slot = taken
		return reserveErr
	})
	if err != nil {
		return nil, err
	}
	return slot, nil
}

// Ready takes a place on the host name, waiting for one when the host is set to.
func (p Placer) Ready(ctx context.Context, name string) (*state.HostSlot, error) {
	if name == "" {
		return state.NoHostSlot(), nil
	}
	return p.takeSlot(func(reserve fleet.Reserve) error { return p.Placement.AdmitOrWait(ctx, name, reserve) })
}

// ReadyForSession takes a place on the host name for a session of project, and refuses with the other hosts it could run on.
func (p Placer) ReadyForSession(ctx context.Context, name, session, project string) (*state.HostSlot, error) {
	if name == "" {
		return state.NoHostSlot(), nil
	}
	request := fleet.Request{Host: name, Session: session, Project: project}
	return p.takeSlot(func(reserve fleet.Reserve) error { return p.Placement.AdmitOrOffer(ctx, request, reserve) })
}

// Worktrees returns the folders of the sessions of the host name.
func (p Placer) Worktrees(name string) (workplaceview.Worktrees, error) {
	if name == "" {
		return p.Local, nil
	}
	_, rem, err := p.remoteOn(name)
	if err != nil {
		return nil, err
	}
	return rem, nil
}

// Workspace returns the directory the host name holds its repositories in.
func (p Placer) Workspace(name string) (string, error) {
	if name == "" {
		return p.Store.WorkspaceRoot(), nil
	}
	host, _, err := p.Placement.Reach(name)
	if err != nil {
		return "", err
	}
	return host.Workspace, nil
}

// Materialize writes what assigned gives its sessions into worktreePath on the host name.
func (p Placer) Materialize(ctx context.Context, name string, assigned agent.Agent, worktreePath string) error {
	host, rem, err := p.remoteOn(name)
	if err != nil {
		return err
	}
	payload, err := shipment.Pack(ctx, p.Workspaces, assigned, worktreePath, host.Bin)
	if err != nil {
		return err
	}
	return rem.Materialize(ctx, worktreePath, payload)
}

// MaterializeMCP writes the servers of selection into worktreePath on the host name, for a backend of this kind.
func (p Placer) MaterializeMCP(ctx context.Context, name, kind string, selection agent.MCPSelection, worktreePath string) error {
	_, rem, err := p.remoteOn(name)
	if err != nil {
		return err
	}
	payload, err := shipment.PackServers(kind, selection, p.Workspaces.SelfToolsOff)
	if err != nil {
		return err
	}
	return rem.ProvisionMCP(ctx, worktreePath, payload)
}

// CheckProject refuses a project the host name is closed to.
func (p Placer) CheckProject(name, project string) error {
	if name == "" {
		return nil
	}
	return p.Placement.CheckProject(name, project)
}

// CheckAccount refuses a profile of vendor the host name does not hold.
func (p Placer) CheckAccount(ctx context.Context, name, vendor, profile string) error {
	remote, err := p.remoteWorktreeOn(name, "", "", vendor)
	if err != nil {
		return err
	}
	return account.CheckChoice(ctx, account.NewRemote(name, remote), profile)
}

// AccountEnd returns the machine whose accounts session chooses from.
func (p Placer) AccountEnd(session account.Session) (account.End, error) {
	if session.Host == "" {
		return account.Local{Vendor: session.Vendor, Dir: session.Dir, Profiles: p.Profiles}, nil
	}
	remote, err := p.remoteWorktreeOn(session.Host, session.Project, session.RemoteDir, session.Vendor)
	if err != nil {
		return nil, err
	}
	return account.NewRemote(session.Host, remote), nil
}

func (p Placer) remoteWorktreeOn(hostName, project, dir, backend string) (sessionmove.RemoteWorktree, error) {
	host, transport, err := p.Placement.Reach(hostName)
	if err != nil {
		return sessionmove.RemoteWorktree{}, err
	}
	return sessionmove.RemoteWorktree{Run: transport, Bin: host.Bin, Repo: projects.RepoDirectory(host.Workspace, project), Instance: p.Local.InstanceID(), Dir: dir, Backend: backend}, nil
}

// EnsureProject brings project into repo on the host name when it is not there yet.
func (p Placer) EnsureProject(ctx context.Context, name, project, repo string) error {
	if name == "" {
		return nil
	}
	return p.Placement.EnsureRepository(ctx, name, project, repo)
}
