package hostview

import (
	"cmp"
	"context"
	"os"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/session/account"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// AccountsReader reads the accounts set up on a host.
type AccountsReader interface {
	AccountsOf(ctx context.Context, name string) (fleet.HostAccounts, error)
}

// Moves gives the hosts of Placer as sessions move between them.
type Moves struct {
	Placer   Placer
	Accounts AccountsReader
}

// Allow refuses a host that may not run session.
func (h Moves) Allow(session relocation.Session, host string) error {
	if _, err := h.Placer.Store.SessionProjectHost(session.Name, cmp.Or(host, fleet.Local)); err != nil {
		return projects.HostFault(err)
	}
	if host == "" {
		return nil
	}
	registered, found := h.Placer.Store.FindHost(host)
	if !found {
		return fleet.NotRegistered(h.Placer.Store.SnapshotHosts(), host)
	}
	return registered.CheckProject(session.Project)
}

// AllowAccount refuses a host that does not hold the account of session.
func (h Moves) AllowAccount(ctx context.Context, session relocation.Session, host string) error {
	if host == "" {
		return account.CheckChoice(ctx, account.Local{Vendor: session.Backend, Profiles: h.Placer.Profiles}, session.Account)
	}
	return h.Placer.CheckAccount(ctx, host, session.Backend, session.Account)
}

// Reserve takes a place on host, given back by what it returns.
func (h Moves) Reserve(ctx context.Context, host string) (func(), error) {
	if host == "" {
		return state.NoHostSlot().Release, nil
	}
	slot, err := h.Placer.takeSlot(func(reserve fleet.Reserve) error { return h.Placer.Placement.Admit(ctx, host, reserve) })
	if err != nil {
		return nil, err
	}
	return slot.Release, nil
}

// Sides returns the folder session leaves and the one it takes on host.
func (h Moves) Sides(session relocation.Session, host string) (relocation.Sides, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return relocation.Sides{}, err
	}
	side := moveSide{project: session.Repo, name: session.Name, dir: session.Worktree, home: home, backend: session.Backend}
	origin, err := h.moveEndAt(session.Host, side)
	if err != nil {
		return relocation.Sides{}, err
	}
	side.dir, err = h.sessionDirOn(host, session.Repo, session.Name)
	if err != nil {
		return relocation.Sides{}, err
	}
	side.create = true
	destination, err := h.moveEndAt(host, side)
	if err != nil {
		return relocation.Sides{}, err
	}
	return relocation.Sides{Origin: origin, Destination: destination, Worktree: side.dir}, nil
}

type moveEnd interface {
	sessionmove.Origin
	sessionmove.Target
}

type moveSide struct {
	project string
	name    string
	dir     string
	home    string
	backend string
	create  bool
}

func (h Moves) moveEndAt(hostName string, side moveSide) (moveEnd, error) {
	if hostName == "" {
		return h.localMoveEnd(side), nil
	}
	host, transport, err := h.Placer.Placement.Reach(hostName)
	if err != nil {
		return nil, err
	}
	remote := h.Placer.Remote(transport, host.Bin)
	repo := projects.RepoDirectory(host.Workspace, side.project)
	end := sessionmove.RemoteWorktree{
		Run:      transport,
		Bin:      host.Bin,
		Repo:     repo,
		Instance: h.Placer.Local.InstanceID(),
		Dir:      side.dir,
		Backend:  side.backend,
		Remove: func(ctx context.Context) error {
			return remote.RemoveAt(ctx, repo, side.dir, true)
		},
	}
	if side.create {
		end.Create = func(ctx context.Context) error {
			return relocation.CreateAt(ctx, side.dir, func(ctx context.Context) (string, error) {
				return remote.Create(ctx, repo, side.name, "")
			})
		}
	}
	return end, nil
}

func (h Moves) localMoveEnd(side moveSide) sessionmove.LocalWorktree {
	repo := projects.RepoDirectory(h.Placer.Store.WorkspaceRoot(), side.project)
	end := sessionmove.LocalWorktree{
		Dir:     side.dir,
		Home:    side.home,
		Backend: side.backend,
		Remove: func(ctx context.Context, path string) error {
			return h.Placer.Local.RemoveAt(ctx, repo, path, true)
		},
	}
	if side.create {
		end.Create = func(ctx context.Context) error {
			return relocation.CreateAt(ctx, side.dir, func(ctx context.Context) (string, error) {
				return h.Placer.Local.Create(ctx, repo, side.name, "")
			})
		}
	}
	return end
}

func (h Moves) sessionDirOn(hostName, project, name string) (string, error) {
	if hostName == "" {
		return h.Placer.Local.Path(projects.RepoDirectory(h.Placer.Store.WorkspaceRoot(), project), name), nil
	}
	host, remote, err := h.Placer.remoteOn(hostName)
	if err != nil {
		return "", err
	}
	return remote.Path(projects.RepoDirectory(host.Workspace, project), name), nil
}
