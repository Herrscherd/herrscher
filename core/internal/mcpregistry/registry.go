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

// ProbeEnvironment returns the variables of the daemon's environment a probed server inherits. Any other variable of the daemon
// stays out of its process.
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

// Resolve returns the server of the record with its environment values read from the vault in dir.
func Resolve(ctx context.Context, record state.MCPServer, dir string) (agent.MCPServer, error) {
	env, err := readEnv(ctx, dir, record)
	if err != nil {
		return agent.MCPServer{}, err
	}
	return agent.MCPServer{
		Name:     record.Name,
		Type:     record.Transport,
		URL:      record.URL,
		Command:  record.Command,
		Args:     record.Args,
		Env:      env,
		Disabled: record.Status == state.MCPDisabled,
	}, nil
}

// Scope says which servers a session keeps: the set of its agent, inherited from parent when the agent has none, and the cut of the
// session itself. Every field may be empty.
type Scope struct {
	Agent   string
	Parent  string
	Session string
}

// Servers returns every server of the registry, sorted by name, with its environment values read from the vault in dir. A server
// the scope does not keep is marked Unused.
func Servers(ctx context.Context, store *state.State, dir string, scope Scope) ([]agent.MCPServer, error) {
	records := store.SnapshotMCPServers()
	kept := store.ActiveMCPNames(scope.Agent, scope.Parent, scope.Session)
	servers := make([]agent.MCPServer, 0, len(records))
	for idx := range records {
		server, err := Resolve(ctx, records[idx], dir)
		if err != nil {
			return nil, err
		}
		server.Unused = !slices.Contains(kept, server.Name)
		servers = append(servers, server)
	}
	return servers, nil
}

// Source returns the registry of store as the MCP source of a session with the given scope, reading the values from the vault in dir
// each time it is called.
func Source(ctx context.Context, store *state.State, dir string, scope Scope) agent.MCPSource {
	return func() ([]agent.MCPServer, error) {
		return Servers(ctx, store, dir, scope)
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

// ForgetServer removes every environment entry of server from the vault in dir and returns how many it removed. It reads the
// entries the vault holds, so it also reaches a server the registry no longer names.
func ForgetServer(ctx context.Context, dir, server string) (int, error) {
	if !agent.ValidMCPName(server) {
		return 0, &agent.InvalidMCPNameError{Name: server}
	}
	prefix := agent.VaultNameOfEnv(server, "")
	removed := 0
	err := vault.Edit(ctx, dir, false, func(opened *vault.Vault) error {
		for _, info := range opened.List() {
			if !strings.HasPrefix(info.Name, prefix) {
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

// Forget removes the environment entries of server named by keys from the vault in dir. An entry already gone is not an error.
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
