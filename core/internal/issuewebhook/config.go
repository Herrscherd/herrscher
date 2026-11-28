// Package issuewebhook receives the GitHub webhook deliveries that announce issues and hands the verified issues to a dispatcher.
package issuewebhook

import (
	"errors"
	"net"
)

const minSecretBytes = 16

var (
	// ErrAddress reports a listen address that is not host:port.
	ErrAddress = errors.New("webhook address is not host:port")
	// ErrSecretMissing reports a listen address set without the secret that signs the deliveries.
	ErrSecretMissing = errors.New("webhook address set without a secret")
	// ErrSecretShort reports a secret too short to resist guessing.
	ErrSecretShort = errors.New("webhook secret is shorter than 16 bytes")
)

// Config is the webhook listener: an address to listen on and the secret every delivery is signed with. The zero value is disabled.
type Config struct {
	addr   string
	secret []byte
}

// ParseConfig checks the listen address and the secret. An empty address disables the listener and the secret is then not read. An address needs a secret of at least 16 bytes.
func ParseConfig(addr, secret string) (Config, error) {
	if addr == "" {
		return Config{}, nil
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return Config{}, ErrAddress
	}
	if secret == "" {
		return Config{}, ErrSecretMissing
	}
	if len(secret) < minSecretBytes {
		return Config{}, ErrSecretShort
	}
	return Config{addr: addr, secret: []byte(secret)}, nil
}

// Enabled reports whether the listener runs.
func (c Config) Enabled() bool { return c.addr != "" }

// Addr is the address the listener binds, empty when it is disabled.
func (c Config) Addr() string { return c.addr }
