package oauthflow

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/Herrscherd/herrscher/core/vault"
)

const tokenKind = "oauth_token"

// VaultStore keeps the tokens of each instance as one entry of the vault in dir,
// the state directory of the daemon, so that the access and refresh tokens are
// written together.
type VaultStore struct {
	Dir string
}

// Load reads the tokens of slot, or returns ErrNoTokens when the vault holds none.
func (s VaultStore) Load(_ context.Context, slot string) (Tokens, error) {
	opened, err := vault.Open(s.Dir)
	if err != nil {
		return Tokens{}, err
	}
	value, err := opened.Value(slot)
	if errors.Is(err, vault.ErrNotFound) {
		return Tokens{}, ErrNoTokens
	}
	if err != nil {
		return Tokens{}, err
	}
	var tokens Tokens
	if err := json.Unmarshal([]byte(value), &tokens); err != nil {
		return Tokens{}, err
	}
	return tokens, nil
}

// Save writes the tokens of slot, creating the vault on the first write.
func (s VaultStore) Save(ctx context.Context, slot string, tokens Tokens) error {
	raw, err := json.Marshal(tokens)
	if err != nil {
		return err
	}
	return vault.Edit(ctx, s.Dir, true, func(opened *vault.Vault) error {
		return opened.Set(slot, tokenKind, string(raw))
	})
}
