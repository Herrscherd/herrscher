package host

import (
	"context"
	"log/slog"
	"os"

	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcmd"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/mcpview"
	"github.com/Herrscherd/herrscher/core/statedir"
)

// MCPWeightDeadline is how long the operator waits for the daemon's mcp weight report: the whole measure budget plus the margin for the servers still stopping.
const MCPWeightDeadline = mcpweight.DefaultBudget + mcpweight.ReplyMargin

type mcpUsage struct {
	store  *state.State
	agents *agent.Store
	log    *slog.Logger
}

func (u mcpUsage) visible(ctx context.Context, agentName string) bool {
	return visibleTo(u.store, u.agents, u.log, agentName, authz.PrincipalFrom(ctx))
}

func mountMCPFamily(reg *cli.Registry, messages *clitext.Messages, lang languageSource, registry *mcpregistry.Registry, folders *provision.Desk, usage mcpUsage) error {
	node, err := mcpcmd.Family(mcpcmd.Needs{
		Registry:    registry,
		Messages:    messages,
		Lang:        lang,
		ChangeLimit: provision.OperationTimeout,
		Links:       os.Stderr,
		Home:        os.UserHomeDir,
		Engines:     declaration.MCPEngines,
		Providers:   providerLooks(folders),
		Calls:       agentlaunch.MCPCallsReader(statedir.DefaultStatePath()),
		Visible:     usage.visible,
	})
	if err != nil {
		return err
	}
	return reg.MountNative(node)
}

func providerLooks(folders *provision.Desk) func(context.Context, func(kind string) (string, bool)) []mcpcmd.ProviderLook {
	return func(ctx context.Context, relOf func(kind string) (string, bool)) []mcpcmd.ProviderLook {
		files := folders.LookFiles(ctx, relOf)
		looks := make([]mcpcmd.ProviderLook, 0, len(files))
		for idx := range files {
			looks = append(looks, providerLook(files[idx]))
		}
		return looks
	}
}

func providerLook(file agent.SessionFile) mcpcmd.ProviderLook {
	return mcpcmd.ProviderLook{Kind: file.Kind, Tracked: file.Look.Tracked, State: providerState(file.Look.State)}
}

func providerState(found agent.FileState) mcpcmd.ProviderState {
	switch found {
	case agent.FileStale:
		return mcpcmd.ProviderStale
	case agent.FileConsent:
		return mcpcmd.ProviderConsent
	case agent.FileFailed:
		return mcpcmd.ProviderFailed
	case agent.FileCurrent:
		return mcpcmd.ProviderCurrent
	}
	return mcpcmd.ProviderCurrent
}

func newMCPRegistry(agents mcpAgents, sessions mcpSessions, keeper *mcpregistry.Keeper, measurer mcpregistry.Measurer, selfToolsOff func() bool) *mcpregistry.Registry {
	return mcpregistry.New(mcpregistry.Needs{
		Store:        sessions.Store,
		Keeper:       keeper,
		Measurer:     measurer,
		Agents:       agents,
		Sessions:     sessions,
		Tracked:      agent.IsTrackedFile,
		LocalPerson:  authz.LocalPersonID,
		SelfToolsOff: selfToolsOff,
	})
}

type mcpAgents struct {
	agents agentLookup
}

func (a mcpAgents) Known(name string) error {
	if _, ok := a.agents.Get(name); !ok {
		return &agent.UnknownError{Name: name}
	}
	return nil
}

func (a mcpAgents) SelectMCP(name, role string, declared []mcp.Server) (mcpregistry.Selection, error) {
	found, ok := a.agents.Get(name)
	if !ok {
		return mcpregistry.Selection{}, &agent.UnknownError{Name: name}
	}
	selected, err := found.SelectMCPFrom(role, provisionedServers(declared))
	if err != nil {
		return mcpregistry.Selection{}, agent.Explain(err, name)
	}
	servers := make([]string, 0, len(selected.Servers))
	for idx := range selected.Servers {
		servers = append(servers, selected.Servers[idx].Name)
	}
	return mcpregistry.Selection{Role: selected.Role, Applied: selected.Applied, Servers: servers, Kept: selected.Kept, Dropped: selected.Dropped}, nil
}

type mcpSessions struct {
	mcpview.Sessions

	table   *sessionTable
	folders *provision.Desk
}

func (s mcpSessions) HoldsToken(ctx context.Context, session string) bool {
	return s.table.tokens.Matches(session, authz.CallerToken(ctx))
}

func (s mcpSessions) ChangeMCPUse(ctx context.Context, change func() error) error {
	return s.folders.ChangeMCPUse(ctx, change)
}

func (s mcpSessions) SignedIn(person string) {
	s.table.arrivals.Signal(person)
}
