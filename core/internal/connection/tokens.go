package connection

import (
	"context"
	"errors"
	"os"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/vault"
)

const tokenVaultKind = "secret"

// ErrNoToken reports a connection whose token the vault does not hold.
var ErrNoToken = localized.NewSentinel(clitext.HostFaultConnectionNoAuth, "herrscher: this connection holds no token in the vault")

// Tokens keeps the tokens of the declared connections in the vault of one folder.
type Tokens struct {
	dir string
}

// TokenLoader returns the token of a connection, and whether the vault holds one.
type TokenLoader func(ctx context.Context, connID string) (string, bool, error)

// NewTokens returns the tokens kept in the vault of the given folder.
func NewTokens(dir string) Tokens {
	return Tokens{dir: dir}
}

// StoredTokens returns the tokens kept in the vault of this machine.
func StoredTokens() Tokens {
	return NewTokens(vault.DefaultDir())
}

// TokenOf returns the token the backend of a connection declares, and whether it declares one.
func TokenOf(connID string) (contracts.TokenDeclaration, bool) {
	return declaration.Token(TypeOf(connID))
}

// VaultEntry is the name under which the vault keeps the token of a connection.
func VaultEntry(connID string) string {
	decl, _ := TokenOf(connID)
	return decl.VaultPrefix + NameOf(connID)
}

// Load returns the token of a connection, and whether the vault holds one.
func (t Tokens) Load(ctx context.Context, connID string) (string, bool, error) {
	if !t.present() {
		return "", false, nil
	}
	return loadToken(ctx, t.read, connID)
}

// Holds reports whether the vault gives a token for the connection.
func (t Tokens) Holds(ctx context.Context, connID string) bool {
	_, held, err := t.Load(ctx, connID)
	return err == nil && held
}

// Store puts the token of a connection in the vault, and creates the vault when there is none.
func (t Tokens) Store(ctx context.Context, connID, token string) error {
	if _, declared := TokenOf(connID); !declared {
		return ErrNoToken
	}
	return vault.Edit(ctx, t.dir, true, func(opened *vault.Editor) error {
		return opened.Set(VaultEntry(connID), tokenVaultKind, token)
	})
}

// Forget drops the token of a connection from the vault, when it holds one.
func (t Tokens) Forget(ctx context.Context, connID string) error {
	if _, declared := TokenOf(connID); !declared || !t.present() {
		return nil
	}
	err := vault.Edit(ctx, t.dir, false, func(opened *vault.Editor) error {
		return opened.Remove(VaultEntry(connID))
	})
	if errors.Is(err, vault.ErrNotFound) {
		return nil
	}
	return err
}

// Open unlocks the vault once and returns how to load tokens from it, for a caller that reads several. Without a vault, no connection holds a token.
func (t Tokens) Open(ctx context.Context) (TokenLoader, error) {
	if !t.present() {
		return func(context.Context, string) (string, bool, error) { return "", false, nil }, nil
	}
	opened, err := vault.Open(ctx, t.dir)
	if err != nil {
		return nil, err
	}
	read := func(_ context.Context, name string) (string, error) { return opened.Value(name) }
	return func(loadCtx context.Context, connID string) (string, bool, error) {
		return loadToken(loadCtx, read, connID)
	}, nil
}

func (t Tokens) present() bool {
	_, err := os.Stat(vault.FilePath(t.dir))
	return !errors.Is(err, os.ErrNotExist)
}

func (t Tokens) read(ctx context.Context, name string) (string, error) {
	opened, err := vault.Open(ctx, t.dir)
	if err != nil {
		return "", err
	}
	return opened.Value(name)
}

func loadToken(ctx context.Context, read func(context.Context, string) (string, error), connID string) (string, bool, error) {
	if _, declared := TokenOf(connID); !declared {
		return "", false, nil
	}
	loader := keyproxy.Loader{Vault: read}
	secret, err := loader.Load(ctx, config.KeySource{Name: connID, Vault: VaultEntry(connID)})
	if errors.Is(err, vault.ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return secret.Value(), true, nil
}
