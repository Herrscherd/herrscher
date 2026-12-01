package devices_test

import (
	"bytes"
	"crypto/rand"
	"crypto/x509"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/devices"
)

func parsedDaemonChain(t *testing.T) (*devices.Authority, []*x509.Certificate) {
	t.Helper()
	authority, server, err := loadListener(t.TempDir(), epochInstant(), rand.Reader, false, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	chain := make([]*x509.Certificate, 0, len(server.Certificate))
	for _, der := range server.Certificate {
		cert, parseErr := x509.ParseCertificate(der)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		chain = append(chain, cert)
	}
	return authority, chain
}

func TestTheAuthorityOfAServedDaemonChainIsRecognised(t *testing.T) {
	authority, chain := parsedDaemonChain(t)
	found, err := devices.DaemonAuthority(chain)
	if err != nil {
		t.Fatalf("a daemon chain must name its authority: %v", err)
	}
	if !bytes.Equal(found.RawSubjectPublicKeyInfo, authority.AuthorityCertificate().RawSubjectPublicKeyInfo) {
		t.Fatal("the authority named by the chain is not the authority of the daemon")
	}
}

func TestAChainWithoutItsAuthorityIsRefused(t *testing.T) {
	_, chain := parsedDaemonChain(t)
	if _, err := devices.DaemonAuthority(chain[:1]); !errors.Is(err, devices.ErrNotDaemonChain) {
		t.Fatalf("a leaf alone must be refused, got %v", err)
	}
}

func TestAChainWhoseAuthorityDidNotSignTheLeafIsRefused(t *testing.T) {
	_, chain := parsedDaemonChain(t)
	_, other := parsedDaemonChain(t)
	mixed := []*x509.Certificate{chain[0], other[1]}
	if _, err := devices.DaemonAuthority(mixed); !errors.Is(err, devices.ErrNotDaemonChain) {
		t.Fatalf("a leaf and a foreign authority must be refused, got %v", err)
	}
}

func TestAChainWhoseLeafIsADeviceCertificateIsRefused(t *testing.T) {
	_, chain := parsedDaemonChain(t)
	reversed := []*x509.Certificate{chain[1], chain[0]}
	if _, err := devices.DaemonAuthority(reversed); !errors.Is(err, devices.ErrNotDaemonChain) {
		t.Fatalf("an authority in the leaf position must be refused, got %v", err)
	}
}
