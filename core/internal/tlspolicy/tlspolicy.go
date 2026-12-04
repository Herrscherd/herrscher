package tlspolicy

import "crypto/tls"

// Base returns the TLS settings every herrscher listener and client starts from: TLS 1.3 only, with the hybrid
// post-quantum key exchange preferred and X25519 kept as the fallback.
func Base() *tls.Config {
	return &tls.Config{
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{tls.X25519MLKEM768, tls.X25519},
	}
}
