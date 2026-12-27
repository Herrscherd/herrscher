package host

import (
	"context"
	"os"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcmd"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// MCPWeightDeadline is how long the operator waits for the daemon's mcp weight report: the whole measure budget plus the margin for the servers still stopping.
const MCPWeightDeadline = mcpweight.DefaultBudget + mcpweight.ReplyMargin

func mountMCPFamily(reg *cli.Registry, messages *clitext.Messages, lang languageSource, registry *mcpregistry.Registry) error {
	node, err := mcpcmd.Family(mcpcmd.Needs{Registry: registry, Messages: messages, Lang: lang, ChangeLimit: provision.OperationTimeout, Links: os.Stderr})
	if err != nil {
		return err
	}
	return reg.MountNative(node)
}

func newMCPRegistry(agents mcpAgents, sessions mcpSessions, keeper *mcpregistry.Keeper, measurer mcpregistry.Measurer) *mcpregistry.Registry {
	return mcpregistry.New(mcpregistry.Needs{
		Store:       sessions.store,
		Keeper:      keeper,
		Measurer:    measurer,
		Agents:      agents,
		Sessions:    sessions,
		Tracked:     agent.IsTrackedFile,
		LocalPerson: authz.LocalPersonID,
	})
}

type mcpAgents struct {
	messages *clitext.Messages
	lang     languageSource
	agents   agentLookup
}

func (a mcpAgents) Known(name string) error {
	if _, ok := a.agents.Get(name); !ok {
		return &UnknownError{Kind: kindAgent, Name: name}
	}
	return nil
}

func (a mcpAgents) SelectMCP(name, role string, declared []mcp.Server) (mcpregistry.Selection, error) {
	found, ok := a.agents.Get(name)
	if !ok {
		return mcpregistry.Selection{}, &UnknownError{Kind: kindAgent, Name: name}
	}
	selected, err := found.SelectMCPFrom(role, provisionedServers(declared))
	if err != nil {
		return mcpregistry.Selection{}, localizedMCPProfileError(a.messages, a.lang(), name, err)
	}
	servers := make([]string, 0, len(selected.Servers))
	for idx := range selected.Servers {
		servers = append(servers, selected.Servers[idx].Name)
	}
	return mcpregistry.Selection{Role: selected.Role, Applied: selected.Applied, Servers: servers, Kept: selected.Kept, Dropped: selected.Dropped}, nil
}

type mcpSessions struct {
	messages  *clitext.Messages
	lang      languageSource
	store     *state.State
	table     *sessionTable
	refresher mcpRefresher
}

func (s mcpSessions) Known(session string) error {
	if _, ok := s.store.FindSession(session); !ok {
		return &NotFoundError{Kind: kindSession, Name: session}
	}
	return nil
}

func (s mcpSessions) Person(session string) (string, bool) {
	found, ok := s.store.FindSession(session)
	return found.Person, ok
}

func (s mcpSessions) HoldsToken(ctx context.Context, session string) bool {
	return s.table.tokens.Matches(session, authz.CallerToken(ctx))
}

func (s mcpSessions) SignedIn(person string) {
	s.table.arrivals.Signal(person)
}
