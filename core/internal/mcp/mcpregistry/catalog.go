package mcpregistry

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

// Scope says which servers a session keeps: its agent's set, inherited from its parent when the agent has none, then its own cut.
type Scope struct {
	Agent   string
	Parent  string
	Session string
}

type recordUpdater interface {
	UpdateMCPServer(name string, change func(*mcp.Record)) (mcp.Record, error)
}

type catalogStore interface {
	recordUpdater
	SnapshotMCPServers() []mcp.Record
	ActiveMCPNames(agent, parent, session string) []string
	MCPAlwaysLoaded() []string
}

// Catalog reads the registered servers with the values the vault holds for them.
type Catalog struct {
	store  catalogStore
	keeper *Keeper
}

// NewCatalog returns the catalog of the servers recorded in store, whose values are held by keeper.
func NewCatalog(store catalogStore, keeper *Keeper) *Catalog {
	return &Catalog{store: store, keeper: keeper}
}

// Servers returns the usable servers of the registry sorted by name; an OAuth server that cannot sign in is marked and left out.
func (c *Catalog) Servers(ctx context.Context, scope Scope) ([]mcp.Server, error) {
	records := c.store.SnapshotMCPServers()
	values, err := c.keeper.read(ctx, c.keeper.Dir, vaultNames(records))
	if err != nil {
		return nil, fmt.Errorf("read the environment of the MCP servers: %w", err)
	}
	kept := c.store.ActiveMCPNames(scope.Agent, scope.Parent, scope.Session)
	always := c.store.MCPAlwaysLoaded()
	outcomes := make([]serverOutcome, len(records))
	probeEach(len(records), func(idx int) {
		outcomes[idx] = c.usableServer(ctx, records[idx], values)
	})
	servers := make([]mcp.Server, 0, len(records))
	var errs []error
	for idx := range outcomes {
		outcome := &outcomes[idx]
		switch {
		case outcome.err != nil:
			errs = append(errs, outcome.err)
		case outcome.usable:
			outcome.server.Unused = !slices.Contains(kept, outcome.server.Name)
			outcome.server.AlwaysLoad = slices.Contains(always, outcome.server.Name)
			servers = append(servers, outcome.server)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return servers, nil
}

// Recorded returns the servers Servers would, as the registry and the vault hold them: no server is called, no token is renewed and no record is marked. An OAuth server is left out when it has no token or when its last resolution failed.
func (c *Catalog) Recorded(ctx context.Context, scope Scope) ([]mcp.Server, error) {
	records := c.store.SnapshotMCPServers()
	values, err := c.keeper.read(ctx, c.keeper.Dir, vaultNames(records))
	if err != nil {
		return nil, fmt.Errorf("read the environment of the MCP servers: %w", err)
	}
	kept := c.store.ActiveMCPNames(scope.Agent, scope.Parent, scope.Session)
	always := c.store.MCPAlwaysLoaded()
	servers := make([]mcp.Server, 0, len(records))
	for idx := range records {
		if unconnectedRemote(records[idx]) || signedOut(records[idx], values) {
			continue
		}
		env, missing := envOf(records[idx], values)
		if missing != nil {
			return nil, missing
		}
		server := recordedServer(records[idx], env)
		server.Unused = !slices.Contains(kept, server.Name)
		server.AlwaysLoad = slices.Contains(always, server.Name)
		servers = append(servers, server)
	}
	return servers, nil
}

func signedOut(record mcp.Record, values map[string]string) bool {
	if record.OAuth == nil || record.Status == mcp.StatusDisabled {
		return false
	}
	return record.Cause == CauseOAuthExpired || record.Cause == CauseOAuthUnavailable || !heldOf(values, record).ok
}

// Inventory returns every server of the registry sorted by name, each flagged unused when the scope does not keep it. Nothing is marked, held or left out: a server that cannot be resolved is described from its record.
func (c *Catalog) Inventory(ctx context.Context, scope Scope) []mcp.Server {
	records := c.store.SnapshotMCPServers()
	kept := c.store.ActiveMCPNames(scope.Agent, scope.Parent, scope.Session)
	always := c.store.MCPAlwaysLoaded()
	servers := make([]mcp.Server, 0, len(records))
	for idx := range records {
		server := inventoryOf(ctx, c.keeper, records[idx])
		server.Unused = !slices.Contains(kept, server.Name)
		server.AlwaysLoad = slices.Contains(always, server.Name)
		servers = append(servers, server)
	}
	return servers
}

func inventoryOf(ctx context.Context, keeper *Keeper, record mcp.Record) mcp.Server {
	if record.OAuth == nil {
		if server, err := resolveRecord(ctx, record, keeper, false); err == nil {
			return server
		}
	}
	return recordedServer(record, nil)
}

func unconnectedRemote(record mcp.Record) bool {
	return record.OAuth == nil && record.URL != "" && record.Status != mcp.StatusConnected && record.Status != mcp.StatusDisabled
}

const probeConcurrency = 4

func probeEach(count int, probe func(idx int)) {
	slots := make(chan struct{}, probeConcurrency)
	var probes sync.WaitGroup
	for idx := range count {
		probes.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			probe(idx)
		})
	}
	probes.Wait()
}

type serverOutcome struct {
	server mcp.Server
	usable bool
	err    error
}

func (c *Catalog) usableServer(ctx context.Context, record mcp.Record, values map[string]string) serverOutcome {
	if unconnectedRemote(record) {
		return serverOutcome{}
	}
	env, err := envOf(record, values)
	if err != nil {
		return serverOutcome{err: err}
	}
	server, err := resolve(ctx, record, c.keeper, env, heldOf(values, record), false)
	switch {
	case NeedsSignIn(err):
		return serverOutcome{err: markSignInNeeded(c.store, record.Name)}
	case ProviderUnavailable(err):
		return serverOutcome{err: markUnavailable(c.store, record.Name)}
	case err != nil:
		return serverOutcome{err: err}
	}
	if record.Cause == CauseOAuthUnavailable {
		if err := markAvailable(c.store, record.Name); err != nil {
			return serverOutcome{err: err}
		}
	}
	return serverOutcome{server: server, usable: true}
}
