package host

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/state"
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
		WaitLimit: manager.HostRoomWait,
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

func (p hostPlacer) Worktrees(name string) (manager.Worktrees, error) {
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
	if name == "" {
		return p.workspaces.Materialize(ctx, assigned, worktreePath, agent.SelfBin())
	}
	host, rem, err := p.remoteOn(name)
	if err != nil {
		return err
	}
	payload, err := stageAgentTar(ctx, p.messages, p.workspaces, assigned, worktreePath, host.Bin)
	if err != nil {
		return err
	}
	return rem.Materialize(ctx, worktreePath, payload)
}

func (p hostPlacer) MaterializeMCP(ctx context.Context, name, kind string, selection agent.MCPSelection, worktreePath string) error {
	if name == "" {
		return p.workspaces.ProvisionMCP(ctx, agent.SessionWorkspace{Worktree: worktreePath, Kind: kind, Selection: selection})
	}
	_, rem, err := p.remoteOn(name)
	if err != nil {
		return err
	}
	payload, err := mcpServersPayload(kind, selection, p.workspaces.SelfToolsOff)
	if err != nil {
		return err
	}
	return rem.ProvisionMCP(ctx, worktreePath, payload)
}

type mcpPayload struct {
	Kind         string            `json:"kind"`
	Servers      []agent.MCPServer `json:"servers"`
	SelfToolsOff bool              `json:"selfToolsOff,omitempty"`
}

func mcpServersPayload(kind string, selection agent.MCPSelection, selfToolsOff bool) (io.Reader, error) {
	payload, err := json.Marshal(mcpPayload{Kind: kind, Servers: selection.Servers, SelfToolsOff: selfToolsOff})
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(payload), nil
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
	return checkAccountChoice(ctx, newRemoteAccounts(name, remote), profile)
}

func (p hostPlacer) checkMovedAccount(ctx context.Context, sess state.Session, destination string) error {
	if destination == "" {
		return checkAccountChoice(ctx, localAccounts{messages: p.messages, vendor: sess.Vendor}, sess.Account)
	}
	return p.CheckAccount(ctx, destination, sess.Vendor, sess.Account)
}

func (p hostPlacer) accountEndFor(sess state.Session) (accountEnd, error) {
	if sess.Host == "" {
		return localAccounts{messages: p.messages, vendor: sess.Vendor, dir: backendDir(sess)}, nil
	}
	remote, err := p.remoteWorktreeOn(sess.Host, sess.RepoName(), sess.RemoteDir(), sess.Vendor)
	if err != nil {
		return nil, err
	}
	return newRemoteAccounts(sess.Host, remote), nil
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
