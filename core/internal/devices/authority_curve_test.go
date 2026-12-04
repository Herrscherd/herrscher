package devices

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"path/filepath"
	"testing"
	"time"
)

func TestAnAuthorityOnP256IsRefusedWithATypedError(t *testing.T) {
	dir := t.TempDir()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(2),
		Subject:               pkix.Name{CommonName: "herrscher device authority"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, authorityCertFile)
	keyPath := filepath.Join(dir, authorityKeyFile)
	if err := writePair(certPath, keyPath, der, key); err != nil {
		t.Fatal(err)
	}
	_, _, err = loadOrCreateAuthorityCertificate(dir, time.Now(), rand.Reader, true)
	if !errors.Is(err, ErrAuthorityCurve) {
		t.Fatalf("a P-256 authority must be refused with ErrAuthorityCurve, got %v", err)
	}
}

func TestANewAuthorityIsSignedWithP384AndSHA384(t *testing.T) {
	cert, key, err := loadOrCreateAuthorityCertificate(t.TempDir(), time.Now(), rand.Reader, false)
	if err != nil {
		t.Fatal(err)
	}
	if key.Curve != elliptic.P384() {
		t.Fatalf("authority curve %s, want P-384", key.Curve.Params().Name)
	}
	if cert.SignatureAlgorithm != x509.ECDSAWithSHA384 {
		t.Fatalf("authority signed with %v, want ECDSA with SHA-384", cert.SignatureAlgorithm)
	}
}
