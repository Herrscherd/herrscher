package devicelink

import (
	"crypto/tls"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/tlspolicy"
)

func renewalTLSConfig(pin devices.AuthorityPin, host string, certificate tls.Certificate) *tls.Config {
	config := pairingTLSConfig(pin, host)
	config.Certificates = []tls.Certificate{certificate}
	return config
}

func pairingTLSConfig(pin devices.AuthorityPin, host string) *tls.Config {
	config := tlspolicy.Herrscher()
	config.InsecureSkipVerify = true
	config.VerifyConnection = func(state tls.ConnectionState) error {
		_, err := devices.VerifyDaemon(pin, host, state.PeerCertificates, time.Now())
		return err
	}
	return config
}
