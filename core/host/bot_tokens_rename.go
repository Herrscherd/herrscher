package host

import (
	"context"
	"errors"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/vault"
)

type vaultTokens struct{}

func (vaultTokens) Keys(ctx context.Context) ([]string, error) {
	return vault.EnvNames(ctx, vault.DefaultDir())
}

func (vaultTokens) Values(ctx context.Context, keys []string) (map[string]string, error) {
	names := make([]string, 0, len(keys))
	for _, key := range keys {
		names = append(names, vault.EnvName(key))
	}
	read, err := vault.Values(ctx, vault.DefaultDir(), names)
	if err != nil {
		return nil, err
	}
	values := make(map[string]string, len(read))
	for _, key := range keys {
		if value, found := read[vault.EnvName(key)]; found {
			values[key] = value
		}
	}
	return values, nil
}

func (vaultTokens) Exchange(ctx context.Context, moves []agent.KeyMove) error {
	return vault.Edit(ctx, vault.DefaultDir(), false, func(editor *vault.Editor) error {
		writes := make([]vault.EntryWrite, 0, len(moves))
		removes := make([]string, 0, len(moves))
		for _, move := range moves {
			writes = append(writes, vault.EntryWrite{Name: vault.EnvName(move.To), Kind: vault.EnvKind, Value: move.Value})
			removes = append(removes, vault.EnvName(move.From))
		}
		return editor.Apply(writes, removes)
	})
}

func (h agentHost) RenameLive(ctx context.Context, name, newName string) []string {
	var unsynced []string
	for index := range h.deps {
		if h.deps[index].Gateway == nil {
			continue
		}
		kind := h.deps[index].Gateway.Manifest().Kind
		renamer, ok := gateway.BotRenamerOf(h.deps[index].Gateway)
		if !ok {
			continue
		}
		err := renamer.RenameBot(ctx, name, newName)
		if errors.Is(err, gateway.ErrNoOwnBot) {
			continue
		}
		if err != nil {
			operatorLogger(h.warnings).Warn("live bot not renamed", "gateway", kind, "agent", name, "err", err)
			unsynced = append(unsynced, kind)
		}
	}
	return unsynced
}
