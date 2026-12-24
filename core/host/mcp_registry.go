package host

import (
	"context"
	"os"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcmd"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// MCPWeightDeadline is how long the operator waits for the daemon's mcp weight report: the whole measure budget plus the margin for the servers still stopping.
const MCPWeightDeadline = mcpweight.DefaultBudget + mcpweight.ReplyMargin

func mountMCPFamily(reg *cli.Registry, messages *clitext.Messages, lang languageSource, registry *mcpregistry.Registry) error {
	node, err := mcpcmd.Family(mcpcmd.Needs{Registry: registry, Messages: messages, Lang: lang, ChangeLimit: manager.MCPOperationTimeout, Links: os.Stderr})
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
		LocalPerson: state.LocalPersonID,
	})
}

type mcpAgents struct {
	messages *clitext.Messages
	lang     languageSource
	agents   agentLookup
}

// Known refuses the name of an agent that does not exist.
func (a mcpAgents) Known(name string) error {
	if _, ok := a.agents.Get(name); !ok {
		return &UnknownError{Kind: kindAgent, Name: name}
	}
	return nil
}

// SelectMCP returns what the role of the agent keeps of the declared servers.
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

// Known refuses the name of a session that does not exist.
func (s mcpSessions) Known(session string) error {
	if _, ok := s.store.FindSession(session); !ok {
		return &NotFoundError{Kind: kindSession, Name: session}
	}
	return nil
}

// Person returns who the session belongs to.
func (s mcpSessions) Person(session string) (string, bool) {
	found, ok := s.store.FindSession(session)
	return found.Person, ok
}

// HoldsToken reports whether the caller of ctx presented the token of the session.
func (s mcpSessions) HoldsToken(ctx context.Context, session string) bool {
	return s.table.tokenMatches(session, authz.CallerToken(ctx))
}

// SignedIn lets the turns that waited for a sign in of the person go on.
func (s mcpSessions) SignedIn(person string) {
	s.table.signIns.signalConnected(person)
}
