package keyproxy

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/vault"
)

var (
	// ErrKeyEmpty reports a key source that yields a blank key.
	ErrKeyEmpty = errors.New("key source yields an empty key")
	// ErrKeyVault reports a key that names a vault entry while no vault is open.
	ErrKeyVault = localized.NewSentinel(clitext.HostFaultKeyVault, "key names a vault entry, but no vault is open")
)

// Secret is one API key, named by its source in the config. Its value never prints.
type Secret struct {
	name  string
	value string
}

// NewSecret wraps a key obtained in code, such as the gateway token, under a name for logs.
func NewSecret(name, value string) Secret {
	return Secret{name: name, value: value}
}

// Name returns the key name given in the config.
func (s Secret) Name() string { return s.name }

// Value returns the key itself; only the forwarding code reads it.
func (s Secret) Value() string { return s.value }

// String prints the key name, never its value.
func (s Secret) String() string {
	return "key " + s.name
}

// GoString prints the key name, never its value, for %#v.
func (s Secret) GoString() string {
	return "keyproxy.Secret(" + s.name + ")"
}

// Loader reads key sources from the vault; Vault is replaceable in tests.
type Loader struct {
	Vault func(ctx context.Context, name string) (string, error)
}

// OSLoader returns the loader that reads the keys of the vault of the daemon state directory.
func OSLoader() Loader {
	return Loader{Vault: readVaultEntry}
}

func readVaultEntry(ctx context.Context, name string) (string, error) {
	opened, err := vault.Open(ctx, vault.DefaultDir())
	if err != nil {
		return "", err
	}
	return opened.Value(name)
}

// Load reads the key a source names and rejects a blank one.
func (l Loader) Load(ctx context.Context, source config.KeySource) (Secret, error) {
	value, err := l.value(ctx, source)
	if err != nil {
		return Secret{}, fmt.Errorf("key %q: %w", source.Name, err)
	}
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return Secret{}, fmt.Errorf("key %q: %w", source.Name, ErrKeyEmpty)
	}
	return Secret{name: source.Name, value: trimmed}, nil
}

func (l Loader) value(ctx context.Context, source config.KeySource) (string, error) {
	if source.Vault == "" {
		return "", config.ErrKeysSource
	}
	if l.Vault == nil {
		return "", ErrKeyVault
	}
	return l.Vault(ctx, source.Vault)
}
