// Package tlspolicy holds the TLS settings of every herrscher listener and client. Links between herrscher processes
// accept only the hybrid post-quantum key exchange; clients of third-party services keep X25519 as a fallback for
// servers that do not speak ML-KEM yet.
package tlspolicy

import (
	"crypto/tls"
	"net/http"
)

// Herrscher returns the TLS settings for a listener or client that talks to a herrscher: TLS 1.3 only, with the hybrid
// post-quantum key exchange as the only accepted curve.
func Herrscher() *tls.Config {
	return EnforceHerrscher(nil)
}

// ThirdParty returns the TLS settings for a client of a third-party service: TLS 1.3 only, with the hybrid post-quantum
// key exchange preferred and X25519 kept as the fallback.
func ThirdParty() *tls.Config {
	return EnforceThirdParty(nil)
}

// EnforceHerrscher returns a copy of cfg, trust and identity settings kept, with the herrscher policy applied.
func EnforceHerrscher(cfg *tls.Config) *tls.Config {
	return enforce(cfg, herrscherCurves())
}

// EnforceThirdParty returns a copy of cfg, trust and identity settings kept, with the third-party policy applied.
func EnforceThirdParty(cfg *tls.Config) *tls.Config {
	return enforce(cfg, thirdPartyCurves())
}

// ThirdPartyTransport returns a copy of the default HTTP transport whose TLS settings follow the third-party policy.
func ThirdPartyTransport() *http.Transport {
	transport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		transport = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	transport = transport.Clone()
	transport.TLSClientConfig = EnforceThirdParty(transport.TLSClientConfig)
	return transport
}

func herrscherCurves() []tls.CurveID {
	return []tls.CurveID{tls.X25519MLKEM768}
}

func thirdPartyCurves() []tls.CurveID {
	return []tls.CurveID{tls.X25519MLKEM768, tls.X25519}
}

func enforce(cfg *tls.Config, curves []tls.CurveID) *tls.Config {
	policy := &tls.Config{}
	if cfg != nil {
		policy = cfg.Clone()
	}
	policy.MinVersion = tls.VersionTLS13
	policy.CurvePreferences = append([]tls.CurveID(nil), curves...)
	return policy
}
