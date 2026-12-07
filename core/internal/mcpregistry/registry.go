// Package mcpregistry reads and writes the environment of the daemon's MCP servers, whose values live in the vault while the
// registry in the state keeps their names.
package mcpregistry

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

const entryKind = "mcp_env"

// ProbeEnvironment returns the variables of the daemon's environment a probed server inherits.
func ProbeEnvironment() []string {
	return []string{"PATH", "HOME", "LANG", "LC_ALL", "TMPDIR", "USER", "LOGNAME"}
}

func readEnv(ctx context.Context, dir string, record state.MCPServer) (map[string]string, error) {
	env := make(map[string]string, len(record.EnvKeys))
	if len(record.EnvKeys) == 0 {
		return env, nil
	}
	err := vault.Edit(ctx, dir, false, func(opened *vault.Vault) error {
		for _, key := range record.EnvKeys {
			value, err := opened.Value(agent.VaultNameOfEnv(record.Name, key))
			if errors.Is(err, vault.ErrNotFound) {
				return &agent.MissingMCPEnvError{Server: record.Name, Key: key}
			}
			if err != nil {
				return fmt.Errorf("read the environment of MCP server %q: %w", record.Name, err)
			}
			env[key] = value
		}
		return nil
	})
	return env, err
}

// Resolve returns the server of the record with its environment values read from the vault of keeper, and the access token
// of an OAuth server renewed only when it is stale.
func Resolve(ctx context.Context, record state.MCPServer, keeper *Keeper) (agent.MCPServer, error) {
	return resolve(ctx, record, keeper, false)
}

// ResolveRenewed is Resolve with the access token of an OAuth server renewed even when it is fresh, for a call the server refused with 401.
func ResolveRenewed(ctx context.Context, record state.MCPServer, keeper *Keeper) (agent.MCPServer, error) {
	return resolve(ctx, record, keeper, true)
}

func resolve(ctx context.Context, record state.MCPServer, keeper *Keeper, force bool) (agent.MCPServer, error) {
	env, err := readEnv(ctx, keeper.Dir, record)
	if err != nil {
		return agent.MCPServer{}, err
	}
	server := agent.MCPServer{
		Name:     record.Name,
		Type:     record.Transport,
		URL:      record.URL,
		Command:  record.Command,
		Args:     record.Args,
		Env:      env,
		Disabled: record.Status == state.MCPDisabled,
	}
	if record.OAuth != nil && !server.Disabled {
		token, err := accessToken(ctx, keeper, record, force)
		if err != nil {
			return agent.MCPServer{}, err
		}
		server.Headers = map[string]string{"Authorization": "Bearer " + token}
	}
	return server, nil
}

// Scope says which servers a session keeps: its agent's set, inherited from its parent when the agent has none, then its own cut.
type Scope struct {
	Agent   string
	Parent  string
	Session string
}

// Servers returns every server of the registry, sorted by name, with its environment values read from the vault of keeper. An OAuth
// server whose sign in is gone or whose provider cannot answer is left out and marked on the registry, without stopping the others.
func Servers(ctx context.Context, store *state.State, keeper *Keeper, scope Scope) ([]agent.MCPServer, error) {
	records := store.SnapshotMCPServers()
	kept := store.ActiveMCPNames(scope.Agent, scope.Parent, scope.Session)
	servers := make([]agent.MCPServer, 0, len(records))
	for idx := range records {
		server, err := Resolve(ctx, records[idx], keeper)
		if NeedsSignIn(err) {
			if markErr := MarkSignInNeeded(store, records[idx].Name); markErr != nil {
				return nil, markErr
			}
			continue
		}
		if ProviderUnavailable(err) {
			if markErr := markUnavailable(store, records[idx].Name); markErr != nil {
				return nil, markErr
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		if records[idx].Cause == CauseOAuthUnavailable {
			if markErr := markAvailable(store, records[idx].Name); markErr != nil {
				return nil, markErr
			}
		}
		server.Unused = !slices.Contains(kept, server.Name)
		servers = append(servers, server)
	}
	return servers, nil
}

// Source returns the registry of store as the MCP source of a session with the given scope.
func Source(ctx context.Context, store *state.State, keeper *Keeper, scope Scope) agent.MCPSource {
	return func() ([]agent.MCPServer, error) {
		return Servers(ctx, store, keeper, scope)
	}
}

// Store writes the environment values of server into the vault in dir, one entry per variable.
func Store(ctx context.Context, dir, server string, env map[string]string) error {
	if len(env) == 0 {
		return nil
	}
	return vault.Edit(ctx, dir, true, func(opened *vault.Vault) error {
		for _, key := range slices.Sorted(maps.Keys(env)) {
			if err := opened.Set(agent.VaultNameOfEnv(server, key), entryKind, env[key]); err != nil {
				return fmt.Errorf("store the environment of MCP server %q: %w", server, err)
			}
		}
		return nil
	})
}

// ForgetServer removes every environment entry of server from the vault in dir and returns how many it removed.
func ForgetServer(ctx context.Context, dir, server string) (int, error) {
	if !agent.ValidMCPName(server) {
		return 0, &agent.InvalidMCPNameError{Name: server}
	}
	prefix := agent.VaultNameOfEnv(server, "")
	slot := OAuthSlot(server)
	removed := 0
	err := vault.Edit(ctx, dir, false, func(opened *vault.Vault) error {
		for _, info := range opened.List() {
			if !strings.HasPrefix(info.Name, prefix) && info.Name != slot {
				continue
			}
			if err := opened.Remove(info.Name); err != nil {
				return fmt.Errorf("forget the environment of MCP server %q: %w", server, err)
			}
			removed++
		}
		return nil
	})
	return removed, err
}

// Forget removes the environment entries of server named by keys from the vault in dir, ignoring those already gone.
func Forget(ctx context.Context, dir, server string, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	return vault.Edit(ctx, dir, false, func(opened *vault.Vault) error {
		for _, key := range keys {
			err := opened.Remove(agent.VaultNameOfEnv(server, key))
			if err != nil && !errors.Is(err, vault.ErrNotFound) {
				return fmt.Errorf("forget the environment of MCP server %q: %w", server, err)
			}
		}
		return nil
	})
}
