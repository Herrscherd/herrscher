package mcpregistry

import (
	"context"
	"fmt"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpauth"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

// ProbeEnvironment returns the variables of the daemon's environment a probed server inherits.
func ProbeEnvironment() []string {
	return []string{"PATH", "HOME", "LANG", "LC_ALL", "TMPDIR", "USER", "LOGNAME"}
}

func vaultNames(records []mcp.Record) []string {
	var names []string
	for idx := range records {
		record := &records[idx]
		for _, key := range record.EnvKeys {
			names = append(names, mcp.VaultNameOfEnv(record.Name, key))
		}
		if record.OAuth != nil {
			names = append(names, OAuthSlot(record.Name))
		}
	}
	return names
}

func envOf(record mcp.Record, values map[string]string) (map[string]string, error) {
	env := make(map[string]string, len(record.EnvKeys))
	for _, key := range record.EnvKeys {
		value, ok := values[mcp.VaultNameOfEnv(record.Name, key)]
		if !ok {
			return nil, &mcp.MissingEnvError{Server: record.Name, Key: key}
		}
		env[key] = value
	}
	return env, nil
}

func resolveRecord(ctx context.Context, record mcp.Record, keeper *Keeper, renew bool) (mcp.Server, error) {
	values, err := keeper.read(ctx, keeper.Dir, vaultNames([]mcp.Record{record}))
	if err != nil {
		return mcp.Server{}, fmt.Errorf("read the environment of MCP server %q: %w", record.Name, err)
	}
	env, err := envOf(record, values)
	if err != nil {
		return mcp.Server{}, err
	}
	return resolve(ctx, record, keeper, env, heldOf(values, record), renew)
}

func recordedServer(record mcp.Record, env map[string]string) mcp.Server {
	return mcp.Server{
		Name:     record.Name,
		Type:     record.Transport,
		URL:      record.URL,
		Command:  record.Command,
		Args:     record.Args,
		Env:      env,
		Disabled: record.Status == mcp.StatusDisabled,
		OAuth:    record.OAuth != nil,
	}
}

func resolve(ctx context.Context, record mcp.Record, keeper *Keeper, env map[string]string, kept heldTokens, renew bool) (mcp.Server, error) {
	server := recordedServer(record, env)
	if server.Disabled {
		return server, nil
	}
	if record.OAuth == nil {
		return server, nil
	}
	if urlErr := mcpauth.CheckServerURL(record.URL); urlErr != nil {
		return mcp.Server{}, urlErr
	}
	if keeper.isHeldUnavailable(record.Name) {
		return mcp.Server{}, oauthflow.ErrProviderUnavailable
	}
	bounded, cancel := context.WithTimeout(ctx, launchBudget)
	defer cancel()
	renewed, err := authorized(bounded, record, keeper, server, kept, renew)
	if err != nil && ctx.Err() == nil && bounded.Err() != nil && !NeedsSignIn(err) {
		err = fmt.Errorf("%w: no answer within %s: %w", oauthflow.ErrProviderUnavailable, launchBudget, err)
	}
	switch {
	case ProviderUnavailable(err):
		keeper.holdUnavailable(record.Name)
	case err == nil:
		keeper.clearUnavailable(record.Name)
	}
	return renewed, err
}

func authorized(ctx context.Context, record mcp.Record, keeper *Keeper, server mcp.Server, kept heldTokens, renew bool) (mcp.Server, error) {
	renewed := renew || !kept.fresh()
	token, err := currentToken(ctx, keeper, record, renew, kept)
	if err != nil {
		return mcp.Server{}, err
	}
	withToken := bearer(server, token)
	if !refusedBy(ctx, keeper, withToken) {
		return withToken, nil
	}
	if renewed {
		return mcp.Server{}, oauthflow.ErrNeedsSignIn
	}
	token, err = accessToken(ctx, keeper, record, true)
	if err != nil {
		return mcp.Server{}, err
	}
	again := bearer(server, token)
	if refusedBy(ctx, keeper, again) {
		return mcp.Server{}, oauthflow.ErrNeedsSignIn
	}
	return again, nil
}

func currentToken(ctx context.Context, keeper *Keeper, record mcp.Record, force bool, kept heldTokens) (string, error) {
	if !force && kept.fresh() && !kept.tokens.NeedsSignIn {
		return kept.tokens.AccessToken, nil
	}
	return accessToken(ctx, keeper, record, force)
}

type heldTokens struct {
	tokens oauthflow.Tokens
	ok     bool
}

func (h heldTokens) fresh() bool {
	return h.ok && h.tokens.Fresh(time.Now())
}

func heldOf(values map[string]string, record mcp.Record) heldTokens {
	raw, ok := values[OAuthSlot(record.Name)]
	if !ok {
		return heldTokens{}
	}
	tokens, err := oauthflow.ParseTokens(raw)
	return heldTokens{tokens: tokens, ok: err == nil}
}

func bearer(server mcp.Server, token string) mcp.Server {
	server.Headers = map[string]string{"Authorization": "Bearer " + token}
	return server
}

func refusedBy(ctx context.Context, keeper *Keeper, server mcp.Server) bool {
	if server.URL == "" {
		return false
	}
	refused, err := mcpweight.Unauthorized(ctx, keeper.Client(), server)
	return err == nil && refused
}
