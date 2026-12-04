// Package tlspolicy holds the TLS settings every herrscher listener and client starts from.
package tlspolicy

import (
	"crypto/tls"
	"net/http"
)

// Base returns the TLS settings every herrscher listener and client starts from: TLS 1.3 only, with the hybrid
// post-quantum key exchange preferred and X25519 kept as the fallback.
func Base() *tls.Config {
	return Enforce(nil)
}

// Enforce returns a copy of cfg, trust and identity settings kept, with the herrscher TLS policy applied.
func Enforce(cfg *tls.Config) *tls.Config {
	policy := &tls.Config{}
	if cfg != nil {
		policy = cfg.Clone()
	}
	policy.MinVersion = tls.VersionTLS13
	policy.CurvePreferences = []tls.CurveID{tls.X25519MLKEM768, tls.X25519}
	return policy
}

// Transport returns a copy of the default HTTP transport whose TLS settings are enforced.
func Transport() *http.Transport {
	transport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		transport = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	transport = transport.Clone()
	transport.TLSClientConfig = Enforce(transport.TLSClientConfig)
	return transport
}
