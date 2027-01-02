// Package mcpregistry keeps the daemon's MCP servers: it registers, probes, signs in, scopes and weighs them. Their records live in
// the store and the values of their environment in the vault.
package mcpregistry

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

// SignInWait is how long the daemon waits for the sign in of a server to be done.
const SignInWait = 10 * time.Minute

// Store keeps the records of the servers and the sets that decide who uses them.
type Store interface {
	catalogStore

	FindMCPServer(name string) (mcp.Record, bool)
	AddMCPServers(records []mcp.Record) error
	RemoveMCPServer(name string) (bool, error)
	MCPListingSnapshot() mcp.Listing
	SetMCPAgentUse(agent, server string, use bool) error
	SetMCPDefaultUse(server string, use bool) error
	SetMCPAlwaysLoad(server string, always bool) error
	SetSessionMCPCut(session, server string, cut bool) error
}

// Measurer starts servers to size the definitions of their tools.
type Measurer interface {
	Probe(ctx context.Context, server mcp.Server) mcpweight.Result
	MeasureAll(ctx context.Context, servers []mcp.Server, budget time.Duration) []mcpweight.Result
}

// Selection is what a role of an agent keeps of the declared servers and of their tools. Applied is false when no profile covers the role.
type Selection struct {
	Role    string
	Applied bool
	Servers []string
	Kept    []string
	Dropped []string
}

// Agents tells which agents exist and which servers their roles start.
type Agents interface {
	Known(agent string) error
	SelectMCP(agent, role string, declared []mcp.Server) (Selection, error)
}

// Sessions tells who a session belongs to and carries a change of the servers in use to the sessions that run.
type Sessions interface {
	Known(session string) error
	Person(session string) (string, bool)
	HoldsToken(ctx context.Context, session string) bool
	ChangeMCPUse(ctx context.Context, change func() error) error
	SignedIn(person string)
}

// Needs is everything a [Registry] is built from. Tracked reports whether git tracks a file, and LocalPerson is who signs in from this machine.
type Needs struct {
	Store        Store
	Keeper       *Keeper
	Measurer     Measurer
	Agents       Agents
	Sessions     Sessions
	Tracked      func(ctx context.Context, path string) (bool, error)
	LocalPerson  string
	SelfToolsOff func() bool
}

// Registry is the daemon's MCP servers and what can be done with them.
type Registry struct {
	needs  Needs
	signIn oauthflow.Gate
}

// New returns the registry built from needs.
func New(needs Needs) *Registry {
	return &Registry{needs: needs}
}

// Listing returns every registered server with the sets that decide its use.
func (r *Registry) Listing() mcp.Listing {
	return r.needs.Store.MCPListingSnapshot()
}

func (r *Registry) find(name string) (mcp.Record, error) {
	if name == "" {
		return mcp.Record{}, refuse(RefusedNoName, name)
	}
	record, found := r.needs.Store.FindMCPServer(name)
	if !found {
		return mcp.Record{}, unknownServer(name)
	}
	return record, nil
}

func checkName(name string) error {
	if name == "" {
		return refuse(RefusedNoName, name)
	}
	if !mcp.ValidName(name) {
		return refuseFor(&mcp.InvalidNameError{Name: name}, RefusedName, name)
	}
	return nil
}

func unknownServer(name string) error {
	return refuseFor(mcp.ErrUnknownServer, RefusedUnknown, name)
}
