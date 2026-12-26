package host

import (
	"context"
	"errors"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
)

func sessionMCPSource(catalog *mcpregistry.Catalog) provision.SourceOf {
	return func(ctx context.Context, scope provision.Scope) agent.MCPSource {
		return func() ([]agent.MCPServer, error) {
			servers, err := catalog.Servers(ctx, mcpregistry.Scope(scope))
			if err != nil {
				return nil, provisionFailure(err)
			}
			return provisionedServers(servers), nil
		}
	}
}

func provisionedServers(servers []mcp.Server) []agent.MCPServer {
	provisioned := make([]agent.MCPServer, 0, len(servers))
	for idx := range servers {
		server := &servers[idx]
		provisioned = append(provisioned, agent.MCPServer{
			Name:     server.Name,
			Type:     server.Type,
			URL:      server.URL,
			Command:  server.Command,
			Args:     server.Args,
			Env:      server.Env,
			Headers:  server.Headers,
			Disabled: server.Disabled,
			Unused:   server.Unused,
			OAuth:    server.OAuth,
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

func localizedMCPProfileError(messages *clitext.Messages, lang i18n.Language, agentName string, err error) error {
	key, params, ok := agent.MaterializeProblem(err, agentName)
	if !ok {
		return err
	}
	text, textErr := messages.Text(i18n.Resolve(lang), key, params)
	if textErr != nil {
		return err
	}
	return cli.Phrase(text, err)
}

func agentMCPServers(catalog *mcpregistry.Catalog) func(context.Context, string) agent.MCPSource {
	return func(ctx context.Context, name string) agent.MCPSource {
		return sessionMCPSource(catalog)(ctx, provision.Scope{Agent: name})
	}
}
