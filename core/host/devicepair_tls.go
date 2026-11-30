package host

import (
	"crypto/tls"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/devices"
)

func pairingTLSConfig(pin devices.AuthorityPin, host string) *tls.Config {
	return &tls.Config{
		InsecureSkipVerify: true,
		MinVersion:         tls.VersionTLS13,
		VerifyConnection: func(state tls.ConnectionState) error {
			_, err := devices.VerifyDaemon(pin, host, state.PeerCertificates, time.Now())
			return err
		},
	}
}
