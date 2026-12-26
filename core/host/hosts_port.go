package host

import (
	"context"
	"path/filepath"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/shipment"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/session/account"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/workplaceview"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

const hostPollInterval = 5 * time.Second

type hostPlacer struct {
	messages   *clitext.Messages
	st         *state.State
	placement  *fleet.Placement
	local      *worktree.Worktreer
	newRemote  func(runner.SSH, string) *worktree.Remote
	workspaces agent.Workspaces
}

func newPlacement(store *state.State, dialer fleet.Dialer, sourceVersion func() string) *fleet.Placement {
	return fleet.NewPlacement(fleet.PlacementNeeds{
		Hosts:     store,
		Connect:   dialer.SSH,
		Verify:    runner.VerifyBinaryOver,
		Version:   sourceVersion,
		LocalCopy: localCopyIn(store),
		WaitLimit: lifecycle.RoomWait,
		Poll:      hostPollInterval,
	})
}

func localCopyIn(store *state.State) func(repo string) string {
	return func(repo string) string { return filepath.Join(store.WorkspaceRoot(), filepath.Base(repo)) }
}

func newHostPlacer(messages *clitext.Messages, store *state.State, placement *fleet.Placement, instanceID string, local *worktree.Worktreer, workspaces agent.Workspaces) hostPlacer {
	return hostPlacer{
		messages:  messages,
		st:        store,
		placement: placement,
		local:     local,
		newRemote: func(transport runner.SSH, bin string) *worktree.Remote {
			return worktree.NewRemote(messages, transport, bin, instanceID)
		},
		workspaces: workspaces,
	}
}

func (p hostPlacer) remoteOn(name string) (fleet.Host, *worktree.Remote, error) {
	host, transport, err := p.placement.Reach(name)
	if err != nil {
		return fleet.Host{}, nil, err
	}
	return host, p.newRemote(transport, host.Bin), nil
}

func (p hostPlacer) takeSlot(admit func(reserve fleet.Reserve) error) (*state.HostSlot, error) {
	var slot *state.HostSlot
	err := admit(func(host fleet.Host) error {
		taken, reserveErr := p.st.ReserveHostSlot(host.Name, host.MaxSessions)
		slot = taken
		return reserveErr
	})
	if err != nil {
		return nil, err
	}
	return slot, nil
}

func (p hostPlacer) Ready(ctx context.Context, name string) (*state.HostSlot, error) {
	if name == "" {
		return state.NoHostSlot(), nil
	}
	return p.takeSlot(func(reserve fleet.Reserve) error { return p.placement.AdmitOrWait(ctx, name, reserve) })
}

func (p hostPlacer) ReadyForSession(ctx context.Context, name, session, project string) (*state.HostSlot, error) {
	if name == "" {
		return state.NoHostSlot(), nil
	}
	request := fleet.Request{Host: name, Session: session, Project: project}
	return p.takeSlot(func(reserve fleet.Reserve) error { return p.placement.AdmitOrOffer(ctx, request, reserve) })
}

func (p hostPlacer) Worktrees(name string) (workplaceview.Worktrees, error) {
	if name == "" {
		return p.local, nil
	}
	_, rem, err := p.remoteOn(name)
	if err != nil {
		return nil, err
	}
	return rem, nil
}

func (p hostPlacer) Workspace(name string) (string, error) {
	if name == "" {
		return p.st.WorkspaceRoot(), nil
	}
	host, _, err := p.placement.Reach(name)
	if err != nil {
		return "", err
	}
	return host.Workspace, nil
}

func (p hostPlacer) Materialize(ctx context.Context, name string, assigned agent.Agent, worktreePath string) error {
	host, rem, err := p.remoteOn(name)
	if err != nil {
		return err
	}
	payload, err := shipment.Pack(ctx, p.workspaces, assigned, worktreePath, host.Bin)
	if err != nil {
		return err
	}
	return rem.Materialize(ctx, worktreePath, payload)
}

func (p hostPlacer) MaterializeMCP(ctx context.Context, name, kind string, selection agent.MCPSelection, worktreePath string) error {
	_, rem, err := p.remoteOn(name)
	if err != nil {
		return err
	}
	payload, err := shipment.PackServers(kind, selection, p.workspaces.SelfToolsOff)
	if err != nil {
		return err
	}
	return rem.ProvisionMCP(ctx, worktreePath, payload)
}

func (p hostPlacer) CheckProject(name, project string) error {
	if name == "" {
		return nil
	}
	return p.placement.CheckProject(name, project)
}

func (p hostPlacer) CheckAccount(ctx context.Context, name, vendor, profile string) error {
	remote, err := p.remoteWorktreeOn(name, "", "", vendor)
	if err != nil {
		return err
	}
	return account.CheckChoice(ctx, account.NewRemote(name, remote), profile)
}

func (p hostPlacer) accountEndFor(session account.Session) (account.End, error) {
	if session.Host == "" {
		return account.Local{Vendor: session.Vendor, Dir: session.Dir, Profiles: localProfiles(p.messages)}, nil
	}
	remote, err := p.remoteWorktreeOn(session.Host, session.Project, session.RemoteDir, session.Vendor)
	if err != nil {
		return nil, err
	}
	return account.NewRemote(session.Host, remote), nil
}

func (p hostPlacer) remoteWorktreeOn(hostName, project, dir, backend string) (sessionmove.RemoteWorktree, error) {
	host, transport, err := p.placement.Reach(hostName)
	if err != nil {
		return sessionmove.RemoteWorktree{}, err
	}
	return sessionmove.RemoteWorktree{Run: transport, Bin: host.Bin, Repo: projects.RepoDirectory(host.Workspace, project), Instance: p.local.InstanceID(), Dir: dir, Backend: backend}, nil
}

func (p hostPlacer) EnsureProject(ctx context.Context, name, project, repo string) error {
	if name == "" {
		return nil
	}
	return p.placement.EnsureRepository(ctx, name, project, repo)
}
