package mcpregistry

import (
	"context"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

// Holder is a session that uses MCP servers: the person who signs in for it, and the servers it keeps.
type Holder struct {
	Person string
	Scope  Scope
}

// AwaitingSignIn names the servers of holder whose sign in its person has still to do. A server another person signs in to is left out: this session cannot repair it.
func (c *Catalog) AwaitingSignIn(ctx context.Context, holder Holder) []string {
	records := c.store.SnapshotMCPServers()
	var awaiting []string
	for _, name := range c.store.ActiveMCPNames(holder.Scope.Agent, holder.Scope.Parent, holder.Scope.Session) {
		found := slices.IndexFunc(records, func(record mcp.Record) bool { return record.Name == name })
		if found < 0 || SignInOwner(records[found], authz.LocalPersonID) != holder.Person {
			continue
		}
		if AwaitsSignIn(records[found]) || c.keeper.LacksTokens(ctx, records[found]) {
			awaiting = append(awaiting, name)
		}
	}
	return awaiting
}
