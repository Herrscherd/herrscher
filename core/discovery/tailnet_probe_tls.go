package discovery

import "crypto/tls"

func probeTLSConfig(fingerprint *Fingerprint) *tls.Config {
	return &tls.Config{
		InsecureSkipVerify: true,
		MinVersion:         tls.VersionTLS13,
		VerifyConnection: func(state tls.ConnectionState) error {
			found, err := daemonFingerprint(state.PeerCertificates)
			*fingerprint = found
			return err
		},
	}
}
