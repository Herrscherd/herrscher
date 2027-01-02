// Package provision writes into the folder of a session what its backend reads there: the persona of its agent, its MCP servers and its approvals hook.
package provision

import (
	"cmp"
	"context"
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

// OperationTimeout bounds one MCP change, from the wait for its slot to the refresh of the sessions it touches.
const OperationTimeout = 2 * time.Minute

// RefreshMargin is the room a caller leaves past OperationTimeout, so the cut of the operation itself answers before the caller's own cut.
const RefreshMargin = 30 * time.Second

const rollbackTimeout = 2 * time.Minute

// Scope names the session whose MCP servers are asked for: its agent, the parent whose set it inherits when the agent has none, and its own name for its cut.
type Scope struct {
	Agent   string
	Parent  string
	Session string
}

// SourceOf gives the MCP servers of the session a scope names.
type SourceOf func(ctx context.Context, scope Scope) agent.MCPSource

// Launch is what a session starts: the kind of its backend, and whether its approvals go through a hook of that backend.
type Launch struct {
	Kind  string
	Gated bool
}

// Session is a recorded session, as its folder is written.
type Session struct {
	Name     string
	Agent    string
	Parent   string
	Host     string
	Folder   string
	Language string
}

// Agents gives the declared agents.
type Agents interface {
	Get(name string) (agent.Agent, bool)
}

// Sessions gives the recorded sessions and the MCP sets they are served from.
type Sessions interface {
	Find(name string) (Session, error)
	All() []Session
	Launch(ctx context.Context, name string) (Launch, error)
	ActiveMCPNames(agentName, parent, session string) []string
	SelfToolsCut(name string) bool
	MCPAlwaysLoaded() []string
	CaptureMCPUse() (restore func() error)
	MarkMCPPending(names []string) error
	ClearMCPPending() error
}

// Hosts writes into the folders of the sessions that run on another machine.
type Hosts interface {
	Materialize(ctx context.Context, host string, profile agent.Agent, folder string) error
	MaterializeMCP(ctx context.Context, host, kind string, selection agent.MCPSelection, folder string) error
}

// Needs is what a Desk works with. Consent answers for the operator when git tracks a file about to be written: without it such a file is refused. Source may call the servers to serve a session, Recorded gives the same servers as the registry records them and calls none. A zero Budget is OperationTimeout, and without Language the texts are English.
type Needs struct {
	Agents     Agents
	Sessions   Sessions
	Hosts      Hosts
	Source     SourceOf
	Recorded   SourceOf
	Workspaces agent.Workspaces
	Consent    func(ctx context.Context, session, rel string, ask bool) bool
	Messages   *clitext.Messages
	Language   func() i18n.Language
	Log        *slog.Logger
	Budget     time.Duration
}

// Desk writes the folders of the sessions, one at a time.
type Desk struct {
	needs     Needs
	slot      chan struct{}
	questions agent.TrackedQuestions
}

// New returns a Desk over needs.
func New(needs Needs) *Desk {
	needs.Budget = cmp.Or(needs.Budget, OperationTimeout)
	if needs.Language == nil {
		needs.Language = func() i18n.Language { return i18n.English }
	}
	return &Desk{needs: needs, slot: make(chan struct{}, 1)}
}

func (d *Desk) writeAgent(ctx context.Context, session Session, profile agent.Agent) error {
	ctx = d.withConsent(ctx, session.Name)
	if session.Host == "" {
		return d.needs.Workspaces.Materialize(ctx, profile, session.Folder, agent.SelfBin())
	}
	return d.needs.Hosts.Materialize(ctx, session.Host, profile, session.Folder)
}

func (d *Desk) writeServers(ctx context.Context, session Session, launch Launch, selection agent.MCPSelection) error {
	ctx = d.withConsent(ctx, session.Name)
	if session.Host == "" {
		return d.needs.Workspaces.ProvisionMCP(ctx, agent.SessionWorkspace{Worktree: session.Folder, Kind: launch.Kind, Selection: selection, Approvals: launch.Gated})
	}
	return d.needs.Hosts.MaterializeMCP(ctx, session.Host, launch.Kind, selection, session.Folder)
}

func (d *Desk) dropNotice(language string, selection agent.MCPSelection) string {
	if !selection.Applied || len(selection.Dropped) == 0 {
		return ""
	}
	return d.needs.Messages.For(d.languageOf(language)).Text(clitext.MCPDropped, clitext.Params{
		clitext.ParamRole:    selection.Role,
		clitext.ParamDropped: clitext.Enumeration(selection.Dropped),
	})
}

func (d *Desk) languageOf(raw string) i18n.Language {
	lang, err := i18n.ParseLanguage(raw)
	if err != nil {
		return i18n.Resolve(d.needs.Language())
	}
	return lang
}
