package memorylink

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestTLSFromEnvReadsPaths(t *testing.T) {
	t.Setenv(transport.EnvTLSCA, "/ca.pem")
	t.Setenv(transport.EnvTLSCert, "/cert.pem")
	t.Setenv(transport.EnvTLSKey, "/key.pem")
	got := TLSFromEnv()
	if got.CAFile != "/ca.pem" || got.CertFile != "/cert.pem" || got.KeyFile != "/key.pem" {
		t.Fatalf("TLSFromEnv = %+v", got)
	}
}

func TestNewResolverKeepsPlaintextWhenUnset(t *testing.T) {
	setTLSEnvEmpty(t)
	r, err := NewResolver(Settings{Messages: clitext.NewMessages(), Log: slog.New(slog.DiscardHandler), TLS: TLSFromEnv()})
	if err != nil {
		t.Fatalf("unset TLS must not fail: %v", err)
	}
	if r.creds != nil {
		t.Fatal("no TLS settings => nil credentials (plaintext loopback)")
	}
}

func TestNewResolverFailsClosedOnHalfConfig(t *testing.T) {
	setTLSEnvEmpty(t)
	t.Setenv(transport.EnvTLSKey, "/key.pem")
	_, err := NewResolver(Settings{Messages: clitext.NewMessages(), Log: slog.New(slog.DiscardHandler), TLS: TLSFromEnv()})
	var half *transport.TLSHalfConfiguredError
	if !errors.As(err, &half) {
		t.Fatalf("half-configured TLS must fail with *TLSHalfConfiguredError, got %v", err)
	}
	if len(half.Missing) != 2 {
		t.Fatalf("missing = %v, want the CA and the certificate", half.Missing)
	}
	requireFrench(t, err, "configuré à moitié", transport.EnvTLSCA)
}

func setTLSEnvEmpty(t *testing.T) {
	t.Helper()
	t.Setenv(transport.EnvTLSCA, "")
	t.Setenv(transport.EnvTLSCert, "")
	t.Setenv(transport.EnvTLSKey, "")
}

func TestNewResolverNamesTheCAFileItCannotUse(t *testing.T) {
	dir := genTestCerts(t)
	setTLSEnv(t, dir)
	unusable := filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(unusable, []byte("pas un certificat\n"), 0o600); err != nil {
		t.Fatalf("write ca: %v", err)
	}
	_, err := NewResolver(Settings{Messages: clitext.NewMessages(), Log: slog.New(slog.DiscardHandler), TLS: TLSFromEnv()})
	var refused *transport.CAFileError
	if !errors.As(err, &refused) || refused.File != unusable {
		t.Fatalf("NewResolver = %v, want a *CAFileError naming %s", err, unusable)
	}
	requireFrench(t, err, "ne contient aucun certificat utilisable", unusable)
}

func requireFrench(t *testing.T, err error, wants ...string) {
	t.Helper()
	text, translated := clitext.NewMessages().ErrorText(i18n.French, err)
	if !translated {
		t.Fatalf("%v has no French text", err)
	}
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("told %q, want it to name %q", text, want)
		}
	}
}

func TestExplainTLSLeavesEveryOtherErrorAsItIs(t *testing.T) {
	other := errors.New("port already bound")
	if got := ExplainTLS(other); !errors.Is(got, other) || got.Error() != other.Error() {
		t.Fatalf("ExplainTLS = %v, want the error untouched", got)
	}
}
