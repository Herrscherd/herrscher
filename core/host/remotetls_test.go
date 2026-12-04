package host

import (
	"errors"
	"testing"

	transport "github.com/Herrscherd/herrscher-transport"
)

func TestRemoteTLSFromEnvReadsPaths(t *testing.T) {
	t.Setenv(transport.EnvTLSCA, "/ca.pem")
	t.Setenv(transport.EnvTLSCert, "/cert.pem")
	t.Setenv(transport.EnvTLSKey, "/key.pem")
	got := RemoteTLSFromEnv()
	if got.CAFile != "/ca.pem" || got.CertFile != "/cert.pem" || got.KeyFile != "/key.pem" {
		t.Fatalf("RemoteTLSFromEnv = %+v", got)
	}
}

func TestNewResolverWithTLSKeepsPlaintextWhenUnset(t *testing.T) {
	setTLSEnvEmpty(t)
	r, err := NewResolverWithTLS(NewMessages(), nil, "", RemoteTLSFromEnv())
	if err != nil {
		t.Fatalf("unset TLS must not fail: %v", err)
	}
	if r.creds != nil {
		t.Fatal("no TLS settings => nil credentials (plaintext loopback)")
	}
}

func TestNewResolverWithTLSFailsClosedOnHalfConfig(t *testing.T) {
	setTLSEnvEmpty(t)
	t.Setenv(transport.EnvTLSKey, "/key.pem")
	_, err := NewResolverWithTLS(NewMessages(), nil, "", RemoteTLSFromEnv())
	var half *transport.TLSHalfConfiguredError
	if !errors.As(err, &half) {
		t.Fatalf("half-configured TLS must fail with *TLSHalfConfiguredError, got %v", err)
	}
	if len(half.Missing) != 2 {
		t.Fatalf("missing = %v, want the CA and the certificate", half.Missing)
	}
}

func setTLSEnvEmpty(t *testing.T) {
	t.Helper()
	t.Setenv(transport.EnvTLSCA, "")
	t.Setenv(transport.EnvTLSCert, "")
	t.Setenv(transport.EnvTLSKey, "")
}
