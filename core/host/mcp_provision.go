package host

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/statedir"
)

func sessionMCPSource(catalog *mcpregistry.Catalog) provision.SourceOf {
	return mcpSourceOver(catalog.Servers)
}

func recordedMCPSource(catalog *mcpregistry.Catalog) provision.SourceOf {
	return mcpSourceOver(catalog.Recorded)
}

func mcpSourceOver(serversOf func(ctx context.Context, scope mcpregistry.Scope) ([]mcp.Server, error)) provision.SourceOf {
	return func(ctx context.Context, scope provision.Scope) agent.MCPSource {
		return func() ([]agent.MCPServer, error) {
			servers, err := serversOf(ctx, mcpregistry.Scope(scope))
			if err != nil {
				return nil, provisionFailure(err)
			}
			return provisionedServers(servers), nil
		}
	}
}

const mcpSessionsDir = "mcp-sessions"

func sessionMCPConfigs(store *state.State, keeper *mcpregistry.Keeper) provision.SessionConfigs {
	return provision.SessionConfigs{
		Dir:    filepath.Join(filepath.Dir(statedir.DefaultStatePath()), mcpSessionsDir),
		Source: sessionMCPSource(mcpregistry.NewCatalog(store, keeper)),
	}
}

func provisionedServers(servers []mcp.Server) []agent.MCPServer {
	provisioned := make([]agent.MCPServer, 0, len(servers))
	for idx := range servers {
		server := &servers[idx]
		provisioned = append(provisioned, agent.MCPServer{
			Name:       server.Name,
			Type:       server.Type,
			URL:        server.URL,
			Command:    server.Command,
			Args:       server.Args,
			Env:        server.Env,
			Headers:    server.Headers,
			Disabled:   server.Disabled,
			Unused:     server.Unused,
			OAuth:      server.OAuth,
			AlwaysLoad: server.AlwaysLoad,
		})
	}
	return provisioned
}

type missingEnvError struct {
	cause   error
	missing agent.MissingMCPEnvError
}

func (e *missingEnvError) Error() string {
	return e.cause.Error()
}

func (e *missingEnvError) Unwrap() []error {
	return []error{e.cause, &e.missing}
}

func provisionFailure(err error) error {
	missing, ok := errors.AsType[*mcp.MissingEnvError](err)
	if !ok {
		return err
	}
	return &missingEnvError{cause: err, missing: agent.MissingMCPEnvError{Server: missing.Server, Key: missing.Key}}
}

func agentMCPServers(catalog *mcpregistry.Catalog) func(context.Context, string) agent.MCPSource {
	return func(ctx context.Context, name string) agent.MCPSource {
		return sessionMCPSource(catalog)(ctx, provision.Scope{Agent: name})
	}
}
