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
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcpauth"
	"github.com/Herrscherd/herrscher/core/internal/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

const entryKind = "mcp_env"

// ProbeEnvironment returns the variables of the daemon's environment a probed server inherits.
func ProbeEnvironment() []string {
	return []string{"PATH", "HOME", "LANG", "LC_ALL", "TMPDIR", "USER", "LOGNAME"}
}

func vaultNames(records []state.MCPServer) []string {
	var names []string
	for idx := range records {
		record := &records[idx]
		for _, key := range record.EnvKeys {
			names = append(names, agent.VaultNameOfEnv(record.Name, key))
		}
		if record.OAuth != nil {
			names = append(names, OAuthSlot(record.Name))
		}
	}
	return names
}

func envOf(record state.MCPServer, values map[string]string) (map[string]string, error) {
	env := make(map[string]string, len(record.EnvKeys))
	for _, key := range record.EnvKeys {
		value, ok := values[agent.VaultNameOfEnv(record.Name, key)]
		if !ok {
			return nil, &agent.MissingMCPEnvError{Server: record.Name, Key: key}
		}
		env[key] = value
	}
	return env, nil
}

// Resolve returns the server of the record with its environment and, for an OAuth server, its token renewed once on a 401.
func Resolve(ctx context.Context, record state.MCPServer, keeper *Keeper) (agent.MCPServer, error) {
	return resolveRecord(ctx, record, keeper, false)
}

// Renew is Resolve with the access token renewed first, for a caller that the server just refused.
func Renew(ctx context.Context, record state.MCPServer, keeper *Keeper) (agent.MCPServer, error) {
	return resolveRecord(ctx, record, keeper, true)
}

func resolveRecord(ctx context.Context, record state.MCPServer, keeper *Keeper, renew bool) (agent.MCPServer, error) {
	values, err := keeper.read(ctx, keeper.Dir, vaultNames([]state.MCPServer{record}))
	if err != nil {
		return agent.MCPServer{}, fmt.Errorf("read the environment of MCP server %q: %w", record.Name, err)
	}
	env, err := envOf(record, values)
	if err != nil {
		return agent.MCPServer{}, err
	}
	return resolve(ctx, record, keeper, env, heldOf(values, record), renew)
}

func resolve(ctx context.Context, record state.MCPServer, keeper *Keeper, env map[string]string, kept heldTokens, renew bool) (agent.MCPServer, error) {
	server := agent.MCPServer{
		Name:     record.Name,
		Type:     record.Transport,
		URL:      record.URL,
		Command:  record.Command,
		Args:     record.Args,
		Env:      env,
		Disabled: record.Status == state.MCPDisabled,
		OAuth:    record.OAuth != nil,
	}
	if server.Disabled {
		return server, nil
	}
	if record.OAuth == nil {
		return server, nil
	}
	if urlErr := mcpauth.CheckServerURL(record.URL); urlErr != nil {
		return agent.MCPServer{}, urlErr
	}
	if keeper.isHeldUnavailable(record.Name) {
		return agent.MCPServer{}, oauthflow.ErrProviderUnavailable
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

func authorized(ctx context.Context, record state.MCPServer, keeper *Keeper, server agent.MCPServer, kept heldTokens, renew bool) (agent.MCPServer, error) {
	renewed := renew || !kept.fresh()
	token, err := currentToken(ctx, keeper, record, renew, kept)
	if err != nil {
		return agent.MCPServer{}, err
	}
	withToken := bearer(server, token)
	if !refusedBy(ctx, keeper, withToken) {
		return withToken, nil
	}
	if renewed {
		return agent.MCPServer{}, oauthflow.ErrNeedsSignIn
	}
	token, err = accessToken(ctx, keeper, record, true)
	if err != nil {
		return agent.MCPServer{}, err
	}
	again := bearer(server, token)
	if refusedBy(ctx, keeper, again) {
		return agent.MCPServer{}, oauthflow.ErrNeedsSignIn
	}
	return again, nil
}

func currentToken(ctx context.Context, keeper *Keeper, record state.MCPServer, force bool, kept heldTokens) (string, error) {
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

func heldOf(values map[string]string, record state.MCPServer) heldTokens {
	raw, ok := values[OAuthSlot(record.Name)]
	if !ok {
		return heldTokens{}
	}
	tokens, err := oauthflow.ParseTokens(raw)
	return heldTokens{tokens: tokens, ok: err == nil}
}

func bearer(server agent.MCPServer, token string) agent.MCPServer {
	server.Headers = map[string]string{"Authorization": "Bearer " + token}
	return server
}

func refusedBy(ctx context.Context, keeper *Keeper, server agent.MCPServer) bool {
	if server.URL == "" {
		return false
	}
	refused, err := mcpweight.Unauthorized(ctx, keeper.Client(), server)
	return err == nil && refused
}

// Scope says which servers a session keeps: its agent's set, inherited from its parent when the agent has none, then its own cut.
type Scope struct {
	Agent   string
	Parent  string
	Session string
}

// Servers returns the usable servers of the registry sorted by name; an OAuth server that cannot sign in is marked and left out.
func Servers(ctx context.Context, store *state.State, keeper *Keeper, scope Scope) ([]agent.MCPServer, error) {
	records := store.SnapshotMCPServers()
	values, err := keeper.read(ctx, keeper.Dir, vaultNames(records))
	if err != nil {
		return nil, fmt.Errorf("read the environment of the MCP servers: %w", err)
	}
	kept := store.ActiveMCPNames(scope.Agent, scope.Parent, scope.Session)
	outcomes := make([]serverOutcome, len(records))
	probeEach(len(records), func(idx int) {
		outcomes[idx] = usableServer(ctx, store, keeper, records[idx], values)
	})
	servers := make([]agent.MCPServer, 0, len(records))
	var errs []error
	for idx := range outcomes {
		outcome := &outcomes[idx]
		switch {
		case outcome.err != nil:
			errs = append(errs, outcome.err)
		case outcome.usable:
			outcome.server.Unused = !slices.Contains(kept, outcome.server.Name)
			servers = append(servers, outcome.server)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return servers, nil
}

func unconnectedRemote(record state.MCPServer) bool {
	return record.OAuth == nil && record.URL != "" && record.Status != state.MCPConnected && record.Status != state.MCPDisabled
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
	server agent.MCPServer
	usable bool
	err    error
}

func usableServer(ctx context.Context, store *state.State, keeper *Keeper, record state.MCPServer, values map[string]string) serverOutcome {
	if unconnectedRemote(record) {
		return serverOutcome{}
	}
	env, err := envOf(record, values)
	if err != nil {
		return serverOutcome{err: err}
	}
	server, err := resolve(ctx, record, keeper, env, heldOf(values, record), false)
	switch {
	case NeedsSignIn(err):
		return serverOutcome{err: MarkSignInNeeded(store, record.Name)}
	case ProviderUnavailable(err):
		return serverOutcome{err: markUnavailable(store, record.Name)}
	case err != nil:
		return serverOutcome{err: err}
	}
	if record.Cause == CauseOAuthUnavailable {
		if err := markAvailable(store, record.Name); err != nil {
			return serverOutcome{err: err}
		}
	}
	return serverOutcome{server: server, usable: true}
}

// Source returns the registry of store as the MCP source of a session with the given scope.
func Source(ctx context.Context, store *state.State, keeper *Keeper, scope Scope) agent.MCPSource {
	return func() ([]agent.MCPServer, error) {
		return Servers(ctx, store, keeper, scope)
	}
}

// InventorySource returns every server of store with its state as the MCP source of a report with the given scope.
func InventorySource(ctx context.Context, store *state.State, keeper *Keeper, scope Scope) agent.MCPSource {
	return func() ([]agent.MCPServer, error) {
		return Inventory(ctx, store, keeper, scope), nil
	}
}

// Inventory returns every server of the registry sorted by name, each flagged unused when the scope does not keep it. Nothing is marked, held or left out: a server that cannot be resolved is described from its record.
func Inventory(ctx context.Context, store *state.State, keeper *Keeper, scope Scope) []agent.MCPServer {
	records := store.SnapshotMCPServers()
	kept := store.ActiveMCPNames(scope.Agent, scope.Parent, scope.Session)
	servers := make([]agent.MCPServer, 0, len(records))
	for idx := range records {
		server := inventoryOf(ctx, keeper, records[idx])
		server.Unused = !slices.Contains(kept, server.Name)
		servers = append(servers, server)
	}
	return servers
}

func inventoryOf(ctx context.Context, keeper *Keeper, record state.MCPServer) agent.MCPServer {
	if record.OAuth == nil {
		if server, err := Resolve(ctx, record, keeper); err == nil {
			return server
		}
	}
	return agent.MCPServer{
		Name:     record.Name,
		Type:     record.Transport,
		URL:      record.URL,
		Command:  record.Command,
		Args:     record.Args,
		Disabled: record.Status == state.MCPDisabled,
		OAuth:    record.OAuth != nil,
	}
}

// Store writes the environment values of server into the vault in dir, one entry per variable.
func Store(ctx context.Context, dir, server string, env map[string]string) error {
	if len(env) == 0 {
		return nil
	}
	return vault.Edit(ctx, dir, true, func(opened *vault.Editor) error {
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
	err := vault.Edit(ctx, dir, false, func(opened *vault.Editor) error {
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
	return vault.Edit(ctx, dir, false, func(opened *vault.Editor) error {
		for _, key := range keys {
			err := opened.Remove(agent.VaultNameOfEnv(server, key))
			if err != nil && !errors.Is(err, vault.ErrNotFound) {
				return fmt.Errorf("forget the environment of MCP server %q: %w", server, err)
			}
		}
		return nil
	})
}
