package manager

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

func registrySource(st *state.State) MCPSourceOf {
	catalog := mcpregistry.NewCatalog(st, mcpregistry.NewKeeper(vault.DefaultDir()))
	return func(ctx context.Context, scope MCPScope) agent.MCPSource {
		return func() ([]agent.MCPServer, error) {
			registered, err := catalog.Servers(ctx, mcpregistry.Scope(scope))
			servers := make([]agent.MCPServer, 0, len(registered))
			for _, server := range registered {
				servers = append(servers, agent.MCPServer{Name: server.Name, Type: server.Type, URL: server.URL, Command: server.Command, Args: server.Args, Env: server.Env, Headers: server.Headers, Disabled: server.Disabled, Unused: server.Unused, OAuth: server.OAuth})
			}
			return servers, err
		}
	}
}
