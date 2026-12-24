package manager

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/usage"
)

type agentStore interface {
	Create(spec agent.CreateSpec) (agent.Agent, error)
	Get(name string) (agent.Agent, bool)
	List() ([]agent.Agent, error)
	Soul(name string) (string, error)
	SetSoul(name, soul string) error
	Reply(name string) (contracts.ReplyRule, error)
	SetReply(name string, rule contracts.ReplyRule) error
	Channels(name string) ([]agent.Channel, error)
	SetReplyWithChannels(name string, rule contracts.ReplyRule, channels []agent.Channel) error
	Rename(name, newName string) error
	Delete(name string) error
	SetDescription(name, text string) error
	SetColor(name, color string) error
	SetAvatar(name, avatar string) error
	SetLanguage(name, lang string) error
	SetTags(name string, tags []string) error
	SetModel(name, model string) error
	SetHost(name, host string) error
	SetAccount(name, account string) error
	SetAccountFallback(name string, value agent.Switch) error
	SetFallbackModel(name, vendor, model string) error
	SetSessionCostBudget(name string, dollars float64) error
	MemoryBudget(name string) (agent.MemoryBudget, error)
	SetMemoryBudget(name string, budget agent.MemoryBudget) error
	SkillsBudget(name string) (agent.SkillsBudget, error)
	SetSkillsBudget(name string, budget agent.SkillsBudget) error
	Default() (string, error)
	SetDefault(name string) error
}

type botTokens interface {
	HasToken(gateway, agent string) bool
	HeldGateways(agent string) []string
	InvalidateVoices()
}

type channelAdmin interface {
	Kind(ctx context.Context, id string) (string, error)
	CreateUnder(ctx context.Context, parentID, name string) (channelID string, err error)
	ForumPost(ctx context.Context, forumID, name, content string) (channelID string, err error)
	Archive(ctx context.Context, id string) error
	Send(ctx context.Context, channelID, content string) error
	ChannelRef(id string) string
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
// from a host: whether it can carry a new session, the worktree lifecycle over
// there, the repository root over there, and a way to put an agent's files in a
// worktree that is not here. All of them are ports, so a local session keeps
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
	CheckAccount(ctx context.Context, name, vendor, profile string) error
	// Worktrees returns the worktree implementation for a host name. An empty
	// name is this machine.
	Worktrees(name string) (Worktrees, error)
	// Workspace returns the workspace root on a host. An empty name gives the
	// daemon's own.
	Workspace(name string) (string, error)
	// Materialize provisions an agent into a worktree on a host.
	Materialize(ctx context.Context, name string, a agent.Agent, worktreePath string) error
	// MaterializeMCP writes the provider files of a backend kind for a selection into a worktree on a host.
	MaterializeMCP(ctx context.Context, name, kind string, selection agent.MCPSelection, worktreePath string) error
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

type updater interface {
	Build(ctx context.Context, pull bool) (version string, err error)
	Restart(ctx context.Context) error
}

type accountFallback interface {
	Balance(ctx context.Context, vendor, planned string) usage.Choice
	TokenConnection(ctx context.Context, person, vendor string) bool
}

type vendorOutage interface {
	Down(vendor string) bool
}

type noticeRouter interface {
	Notify(ctx context.Context, session string, home state.HomeRef, gateways []string, channelID string, lang i18n.Language, notice contracts.Notice)
}

type projectChanges interface {
	ProjectChanged(session, project string, notice contracts.Notice)
}
