package mcpregistry

import (
	"context"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
)

// Weighing is the size of the tool definitions of each server an agent could start, with what its role keeps of them.
type Weighing struct {
	Selection Selection
	Results   []mcpweight.Result
}

// Weigh sizes the servers a role of the agent starts, then names those it is kept from. Without deep the servers are described and not started.
func (r *Registry) Weigh(ctx context.Context, agent, role string, deep bool) (Weighing, error) {
	if err := r.needs.Agents.Known(agent); err != nil {
		return Weighing{}, err
	}
	declared := NewCatalog(r.needs.Store, r.needs.Keeper).Inventory(ctx, Scope{Agent: agent})
	selection, err := r.needs.Agents.SelectMCP(agent, role, declared)
	if err != nil {
		return Weighing{}, err
	}
	var started, withheld []mcp.Server
	for idx := range declared {
		if slices.Contains(selection.Servers, declared[idx].Name) {
			started = append(started, declared[idx])
			continue
		}
		withheld = append(withheld, declared[idx])
	}
	return Weighing{Selection: selection, Results: append(r.weighStarted(ctx, started, deep), withheldResults(withheld)...)}, nil
}

func (r *Registry) weighStarted(ctx context.Context, servers []mcp.Server, deep bool) []mcpweight.Result {
	if !deep {
		results := make([]mcpweight.Result, 0, len(servers))
		for idx := range servers {
			results = append(results, mcpweight.Describe(servers[idx]))
		}
		return results
	}
	secrets := make(map[string][]string, len(servers))
	for idx := range servers {
		secrets[servers[idx].Name] = secretsOf(servers[idx])
	}
	results := r.needs.Measurer.MeasureAll(ctx, servers, mcpweight.DefaultBudget)
	for idx := range results {
		results[idx].Stderr = journalOf(results[idx].Stderr, secrets[results[idx].Name])
	}
	return results
}

func withheldResults(withheld []mcp.Server) []mcpweight.Result {
	var results []mcpweight.Result
	for idx := range withheld {
		switch {
		case withheld[idx].Disabled:
			results = append(results, mcpweight.Withheld(withheld[idx], mcpweight.CauseDisabled))
		case withheld[idx].Unused:
			results = append(results, mcpweight.Withheld(withheld[idx], mcpweight.CauseUnused))
		}
	}
	return results
}
