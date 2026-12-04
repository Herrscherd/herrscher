package devices

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const p256Refusal = "the device authority key is not ECDSA P-384: revoke each paired device, delete the authority files, restart the daemon, then pair the devices again: P-256"

func TestAnAuthorityOnP256IsRefusedWithATypedError(t *testing.T) {
	dir := t.TempDir()
	writeP256Authority(t, dir)
	_, _, err := loadOrCreateAuthorityCertificate(dir, time.Now(), rand.Reader, false)
	if !errors.Is(err, ErrAuthorityCurve) {
		t.Fatalf("a P-256 authority must be refused with ErrAuthorityCurve, got %v", err)
	}
}

func TestAPairedP256AuthoritySaysTheRemedyInOrder(t *testing.T) {
	dir := t.TempDir()
	writeP256Authority(t, dir)
	_, _, err := loadOrCreateAuthorityCertificate(dir, time.Now(), rand.Reader, true)
	if err == nil || err.Error() != p256Refusal {
		t.Fatalf("a paired P-256 authority = %v, want %q", err, p256Refusal)
	}
}

func TestAPairedP256AuthorityIsReplacedOnceTheDevicesAreRevoked(t *testing.T) {
	dir := t.TempDir()
	writeP256Authority(t, dir)
	id, err := NewDeviceID(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	registry := Registry{Devices: []Device{{ID: id}}}
	if !registry.Enrolled() {
		t.Fatal("a device that is not revoked is paired")
	}
	if _, _, err := loadOrCreateAuthorityCertificate(dir, time.Now(), rand.Reader, registry.Enrolled()); !errors.Is(err, ErrAuthorityCurve) {
		t.Fatalf("paired P-256 authority = %v, want ErrAuthorityCurve", err)
	}
	if err := registry.Revoke(time.Now(), id); err != nil {
		t.Fatal(err)
	}
	if registry.Enrolled() {
		t.Fatal("a revoked device is no longer paired")
	}
	for _, name := range []string{authorityCertFile, authorityKeyFile} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	_, key, err := loadOrCreateAuthorityCertificate(dir, time.Now(), rand.Reader, registry.Enrolled())
	if err != nil {
		t.Fatalf("after revoking and deleting the files the authority must be generated: %v", err)
	}
	if key.Curve != elliptic.P384() {
		t.Fatalf("regenerated authority curve %s, want P-384", key.Curve.Params().Name)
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

func writeP256Authority(t *testing.T, dir string) {
	t.Helper()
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
	if err := writePair(filepath.Join(dir, authorityCertFile), filepath.Join(dir, authorityKeyFile), der, key); err != nil {
		t.Fatal(err)
	}
}
