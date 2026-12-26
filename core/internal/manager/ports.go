package manager

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

type agentStore interface {
	Get(name string) (agent.Agent, bool)
	Default() (string, error)
}

// Approvals knows which approval modes the backends of the sessions hold.
type Approvals interface {
	CheckMode(mode string) error
	CheckSession(session, vendor, mode string) error
	Ungated(vendor string) error
	Gated(vendor string) bool
}

const supervisorGrace = 5 * time.Second

type supervisor interface {
	StartWithin(s state.Session, grace time.Duration) error
	StopWithin(name string, grace time.Duration) error
	RestartWithin(s state.Session, grace time.Duration) error
}

// Worktrees owns per-session git worktree lifecycle and reports the base applied.
type Worktrees interface {
	Checkout(ctx context.Context, repo, name, base string) (worktree.Checkout, error)
	CheckoutBranch(ctx context.Context, repo, name, branch, base string) (worktree.Checkout, error)
	DropBranch(ctx context.Context, repo string, created worktree.BranchCreation) (bool, error)
	PreExisting(ctx context.Context, repo, name string) bool
	Claim(path string) (worktree.Claim, error)
	Path(repo, name string) string
	Branch(name string) string
	BranchAt(ctx context.Context, path string) (string, error)
	RemoveAt(ctx context.Context, repo, path string, force bool) error
	Scratch(root, name string) (path string, err error)
	ScratchPath(root, name string) string
	RemoveScratchAt(root, path string) error
}

// Hosts resolves where a session's process runs. The manager needs four things
// from a host: whether it can carry a new session, whether it takes a project,
// the worktree lifecycle over there and the repository root over there. All of them are ports, so a local session keeps
// calling the local Worktreer directly and pays no process spawn for a path it
// shares with nothing.
//
// Exported, unlike its neighbours, because the composition root implements it:
// it is the only piece that needs both the host records and a runner, and
// neither belongs in this package.
type Hosts interface {
	// Ready refuses a host that cannot carry a NEW session, version drift
	// included, and on success holds a place on it. The caller releases that
	// place unless it records the session with it. It is asked at create and at
	// resume time only: an existing session must stay closable on a host this daemon would
	// no longer start one on, and removing a worktree over there needs no
	// agreement on versions.
	Ready(ctx context.Context, name string) (*state.HostSlot, error)
	ReadyForSession(ctx context.Context, name, session, project string) (*state.HostSlot, error)
	// Worktrees returns the worktree implementation for a host name. An empty
	// name is this machine.
	Worktrees(name string) (Worktrees, error)
	// Workspace returns the workspace root on a host. An empty name gives the
	// daemon's own.
	Workspace(name string) (string, error)
	// EnsureProject makes sure repo exists on the host, cloning it from origin
	// when it does not. An empty host name is a no-op: the daemon's own
	// workspace is already where it is.
	EnsureProject(ctx context.Context, name, project, repo string) error
	// CheckProject refuses a project the host does not take, without contacting it. It runs before Ready, so a session
	// that the host would refuse never waits for a place.
	CheckProject(name, project string) error
}

type forges interface {
	Clone(ctx context.Context, spec, workspace string) (projectDir string, err error)
}

type noticeRouter interface {
	Notify(ctx context.Context, session string, current home.Ref, gateways []string, channelID string, lang i18n.Language, notice contracts.Notice)
}

type projectChanges interface {
	ProjectChanged(session, project string, notice contracts.Notice)
}

// Provisioning is a session being created whose folder is ready and holds nothing of its backend yet. Launch says what the session starts once the profile of its agent is known: the zero profile when it has none.
type Provisioning struct {
	Session       string
	Agent         string
	Parent        string
	Host          string
	Folder        string
	Language      string
	AsksApprovals bool
	Launch        func(ctx context.Context, profile agent.Agent) (Launched, error)
}

// Launched is what a session starts: the kind of its backend, and whether its approvals go through a hook of that backend.
type Launched struct {
	Kind  string
	Gated bool
}

// Provisioned is what a new session was given. HookErr is why its approvals hook could not be written, when the session starts all the same.
type Provisioned struct {
	Selection agent.MCPSelection
	HookErr   error
}

// Folders writes what the backend of a session reads in its folder. WriteLimit is the longest a write takes.
type Folders interface {
	Provision(ctx context.Context, asked Provisioning) (Provisioned, error)
	Refresh(ctx context.Context, name string) error
	WriteLimit() time.Duration
}
