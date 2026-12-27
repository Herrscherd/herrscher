package memorylink

import (
	"crypto/tls"
	"crypto/x509"
	"os"

	"google.golang.org/grpc/credentials"

	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/internal/tlspolicy"
)

// TLSFromEnv reads the mTLS settings of the remote plugins from HERRSCHER_TLS_CA, HERRSCHER_TLS_CERT and HERRSCHER_TLS_KEY.
func TLSFromEnv() transport.TLSConfig {
	return transport.TLSConfig{
		CAFile:   os.Getenv(transport.EnvTLSCA),
		CertFile: os.Getenv(transport.EnvTLSCert),
		KeyFile:  os.Getenv(transport.EnvTLSKey),
	}
}

func remoteCredentials(cfg transport.TLSConfig) (credentials.TransportCredentials, error) {
	if err := cfg.Validate(); err != nil {
		return nil, ExplainTLS(err)
	}
	certificate, err := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
	if err != nil {
		return nil, err
	}
	caPEM, err := os.ReadFile(cfg.CAFile)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, ExplainTLS(&transport.CAFileError{File: cfg.CAFile})
	}
	policy := tlspolicy.Herrscher()
	policy.Certificates = []tls.Certificate{certificate}
	policy.RootCAs = pool
	return credentials.NewTLS(policy), nil
}
