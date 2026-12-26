package host

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/clitext"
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
	r, err := NewResolverWithTLS(clitext.NewMessages(), false, "", RemoteTLSFromEnv())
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
	_, err := NewResolverWithTLS(clitext.NewMessages(), false, "", RemoteTLSFromEnv())
	var half *transport.TLSHalfConfiguredError
	if !errors.As(err, &half) {
		t.Fatalf("half-configured TLS must fail with *TLSHalfConfiguredError, got %v", err)
	}
	if len(half.Missing) != 2 {
		t.Fatalf("missing = %v, want the CA and the certificate", half.Missing)
	}
}

func TestNewResolverWithTLSHalfConfiguredLocalizesInFrench(t *testing.T) {
	setTLSEnvEmpty(t)
	t.Setenv(transport.EnvTLSKey, "/key.pem")
	messages := clitext.NewMessages()
	_, err := NewResolverWithTLS(messages, false, "", RemoteTLSFromEnv())
	got := LocalizeError(messages, i18n.French, err).Error()
	if !strings.Contains(got, "configuré à moitié") || !strings.Contains(got, transport.EnvTLSCA) {
		t.Fatalf("French partial TLS message = %q, want the localized text naming %s", got, transport.EnvTLSCA)
	}
	if strings.Contains(got, "half-configured") {
		t.Fatalf("French partial TLS message still in English: %q", got)
	}
}

func TestNewResolverWithTLSCAFileLocalizesInFrench(t *testing.T) {
	dir := genTestCerts(t)
	setTLSEnv(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "ca.pem"), []byte("pas un certificat\n"), 0o600); err != nil {
		t.Fatalf("write ca: %v", err)
	}
	messages := clitext.NewMessages()
	_, err := NewResolverWithTLS(messages, false, "", RemoteTLSFromEnv())
	got := LocalizeError(messages, i18n.French, err).Error()
	if !strings.Contains(got, "ne contient aucun certificat utilisable") {
		t.Fatalf("French CA file message = %q", got)
	}
}

func setTLSEnvEmpty(t *testing.T) {
	t.Helper()
	t.Setenv(transport.EnvTLSCA, "")
	t.Setenv(transport.EnvTLSCert, "")
	t.Setenv(transport.EnvTLSKey, "")
}
