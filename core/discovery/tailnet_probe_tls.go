package discovery

import (
	"crypto/tls"

	"github.com/Herrscherd/herrscher/core/internal/tlspolicy"
)

func probeTLSConfig(fingerprint *Fingerprint) *tls.Config {
	config := tlspolicy.Herrscher()
	config.InsecureSkipVerify = true
	config.VerifyConnection = func(state tls.ConnectionState) error {
		found, err := daemonFingerprint(state.PeerCertificates)
		*fingerprint = found
		return err
	}
	return config
}
