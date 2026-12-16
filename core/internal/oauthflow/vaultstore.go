package oauthflow

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Herrscherd/herrscher/core/vault"
)

const entryKind = "oauth_token"

type storedTokens struct {
	Access      string    `json:"access"`
	Refresh     string    `json:"refresh"`
	Expiry      time.Time `json:"expiry"`
	NeedsSignIn bool      `json:"needs_sign_in,omitempty"`
}

// VaultStore keeps the tokens of each instance as one entry of the vault in dir,
// the state directory of the daemon, so that the access and refresh tokens are
// written together.
type VaultStore struct {
	Dir string
}

// Load reads the tokens of slot, or returns ErrNoTokens when the vault holds none.
func (s VaultStore) Load(ctx context.Context, slot string) (Tokens, error) {
	var tokens Tokens
	err := vault.Read(ctx, s.Dir, func(opened *vault.Vault) error {
		value, err := opened.Value(slot)
		if err != nil {
			return err
		}
		tokens, err = ParseTokens(value)
		return err
	})
	if errors.Is(err, vault.ErrNotFound) {
		return Tokens{}, ErrNoTokens
	}
	return tokens, err
}

// ParseTokens decodes the tokens stored as the value of a slot.
func ParseTokens(raw string) (Tokens, error) {
	var stored storedTokens
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return Tokens{}, err
	}
	return Tokens{AccessToken: stored.Access, RefreshToken: stored.Refresh, Expiry: stored.Expiry, NeedsSignIn: stored.NeedsSignIn}, nil
}

// Save writes the tokens of slot, creating the vault on the first write.
func (s VaultStore) Save(ctx context.Context, slot string, tokens Tokens) error {
	raw, err := json.Marshal(storedTokens{Access: tokens.AccessToken, Refresh: tokens.RefreshToken, Expiry: tokens.Expiry, NeedsSignIn: tokens.NeedsSignIn})
	if err != nil {
		return err
	}
	return vault.Edit(ctx, s.Dir, true, func(opened *vault.Editor) error {
		return opened.Set(slot, entryKind, string(raw))
	})
}

// Forget drops the tokens of slot, and succeeds when the vault holds none.
func (s VaultStore) Forget(ctx context.Context, slot string) error {
	return vault.Edit(ctx, s.Dir, false, func(opened *vault.Editor) error {
		err := opened.Remove(slot)
		if errors.Is(err, vault.ErrNotFound) {
			return nil
		}
		return err
	})
}
