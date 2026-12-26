// Package startupsecret keeps the credentials the daemon receives in its environment, out of reach of the children it starts.
//
// A backend starts its vendor CLI with the environment of this process, and the agent behind that CLI has a shell. Each
// secret is therefore read once at startup, kept in memory and removed from the environment.
package startupsecret

import (
	"os"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

// The variables that carry a daemon credential. A remote host never receives them.
const (
	GatewayURLVar    = "NEUBLOX_GATEWAY_URL"
	GatewayTokenVar  = "NEUBLOX_GATEWAY_TOKEN"
	AnnounceKeyVar   = "HERRSCHER_ANNOUNCE_KEY"
	WebhookSecretVar = "HERRSCHER_WEBHOOK_SECRET"
)

// The credentials of this process, one per use.
var (
	Gateway       = newSecret(GatewayURLVar, GatewayTokenVar)
	AnnounceKey   = newSecret(AnnounceKeyVar)
	WebhookSecret = newSecret(WebhookSecretVar)
)

// Secret is a credential carried by one or more environment variables.
type Secret struct {
	names    []string
	mu       sync.Mutex
	values   map[string]string
	captured bool
}

func newSecret(names ...string) *Secret {
	return &Secret{names: names, values: make(map[string]string, len(names))}
}

// CaptureAll captures every credential of this process.
func CaptureAll() {
	for _, secret := range []*Secret{Gateway, AnnounceKey, WebhookSecret} {
		secret.Capture()
	}
}

// Capture keeps the secret in memory and removes its variables from the environment. A second call keeps the first capture.
func (s *Secret) Capture() {
	s.capture(os.Getenv, os.Unsetenv)
}

func (s *Secret) capture(getenv func(string) string, unsetenv func(string) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, name := range s.names {
		if !s.captured {
			s.values[name] = getenv(name)
		}
		obs.LogCleanup(unsetenv(name))
	}
	s.captured = true
}

// Value returns what the variable carried at the capture, or carries now when the secret was never captured.
func (s *Secret) Value(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read(name)
}

func (s *Secret) read(name string) string {
	if s.captured {
		return s.values[name]
	}
	return os.Getenv(name)
}

// EnvPairs returns the secret as KEY=VALUE entries for the environment of a trusted child, which is this same binary and
// captures it in turn. It is empty when a variable is missing. The pairs never go to a vendor CLI nor on a command line.
func (s *Secret) EnvPairs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	pairs := make([]string, 0, len(s.names))
	for _, name := range s.names {
		value := s.read(name)
		if value == "" {
			return nil
		}
		pairs = append(pairs, name+"="+value)
	}
	return pairs
}

// GatewayCreds returns the credentials of the model gateway, refused when one half is missing.
func GatewayCreds() (contracts.GatewayCreds, error) {
	return contracts.NewGatewayCreds(Gateway.Value(GatewayURLVar), Gateway.Value(GatewayTokenVar))
}
