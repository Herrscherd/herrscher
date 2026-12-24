package mcpregistry

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/vault"
)

const entryKind = "mcp_env"

func storeEnvironment(ctx context.Context, dir, server string, env map[string]string) error {
	if len(env) == 0 {
		return nil
	}
	return vault.Edit(ctx, dir, true, func(opened *vault.Editor) error {
		for _, key := range slices.Sorted(maps.Keys(env)) {
			if err := opened.Set(mcp.VaultNameOfEnv(server, key), entryKind, env[key]); err != nil {
				return fmt.Errorf("store the environment of MCP server %q: %w", server, err)
			}
		}
		return nil
	})
}

func forgetServer(ctx context.Context, dir, server string) (int, error) {
	prefix := mcp.VaultNameOfEnv(server, "")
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

func forgetEnvironment(ctx context.Context, dir, server string, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	return vault.Edit(ctx, dir, false, func(opened *vault.Editor) error {
		for _, key := range keys {
			err := opened.Remove(mcp.VaultNameOfEnv(server, key))
			if err != nil && !errors.Is(err, vault.ErrNotFound) {
				return fmt.Errorf("forget the environment of MCP server %q: %w", server, err)
			}
		}
		return nil
	})
}
