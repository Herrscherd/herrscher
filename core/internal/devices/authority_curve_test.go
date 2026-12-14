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

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestAnAuthorityOnP256IsRefusedWithATypedError(t *testing.T) {
	dir := t.TempDir()
	writeP256Authority(t, dir)
	_, _, _, err := loadOrCreateAuthorityCertificate(dir, time.Now(), rand.Reader, true)
	if !errors.Is(err, ErrAuthorityCurve) {
		t.Fatalf("a P-256 authority with paired devices must be refused with ErrAuthorityCurve, got %v", err)
	}
}

func TestAnUnpairedP256AuthorityIsReplacedWithP384(t *testing.T) {
	dir := t.TempDir()
	writeP256Authority(t, dir)
	_, key, replaced, err := loadOrCreateAuthorityCertificate(dir, time.Now(), rand.Reader, false)
	if err != nil {
		t.Fatalf("a P-256 authority with no paired device must be replaced, got %v", err)
	}
	if key.Curve != elliptic.P384() {
		t.Fatalf("replacement authority curve %s, want P-384", key.Curve.Params().Name)
	}
	if !replaced {
		t.Fatal("the replacement must be reported so the operator is told the old authority went")
	}
	_, reloaded, replaced, err := loadOrCreateAuthorityCertificate(dir, time.Now(), rand.Reader, false)
	if err != nil {
		t.Fatal(err)
	}
	if replaced || reloaded.Curve != elliptic.P384() {
		t.Fatalf("the replaced P-384 authority must load as is, got curve %s replaced %v", reloaded.Curve.Params().Name, replaced)
	}
}

func TestAPairedP256AuthoritySaysTheRemedyInOrder(t *testing.T) {
	dir := t.TempDir()
	writeP256Authority(t, dir)
	_, _, _, err := loadOrCreateAuthorityCertificate(dir, time.Now(), rand.Reader, true)
	if !errors.Is(err, ErrAuthorityCurve) {
		t.Fatalf("a paired P-256 authority = %v, want ErrAuthorityCurve", err)
	}
	english, textErr := clitext.Text(i18n.English, clitext.HostFaultAuthorityCurve, nil)
	if textErr != nil {
		t.Fatal(textErr)
	}
	if err.Error() != english {
		t.Fatalf("a paired P-256 authority = %q, want the English catalogue text %q", err.Error(), english)
	}
	french, textErr := clitext.Text(i18n.French, clitext.HostFaultAuthorityCurve, nil)
	if textErr != nil {
		t.Fatal(textErr)
	}
	if french == english || french == string(clitext.HostFaultAuthorityCurve) {
		t.Fatalf("the French catalogue text %q must differ from English and from the raw key", french)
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
	_, _, _, err = loadOrCreateAuthorityCertificate(dir, time.Now(), rand.Reader, registry.Enrolled())
	if !errors.Is(err, ErrAuthorityCurve) {
		t.Fatalf("paired P-256 authority = %v, want ErrAuthorityCurve", err)
	}
	if err = registry.Revoke(time.Now(), id); err != nil {
		t.Fatal(err)
	}
	if registry.Enrolled() {
		t.Fatal("a revoked device is no longer paired")
	}
	_, key, replaced, err := loadOrCreateAuthorityCertificate(dir, time.Now(), rand.Reader, registry.Enrolled())
	if err != nil {
		t.Fatalf("after revoking the devices the P-256 authority must be replaced: %v", err)
	}
	if key.Curve != elliptic.P384() || !replaced {
		t.Fatalf("replaced authority curve %s replaced %v, want P-384 and reported", key.Curve.Params().Name, replaced)
	}
}

func TestANewAuthorityIsSignedWithP384AndSHA384(t *testing.T) {
	cert, key, _, err := loadOrCreateAuthorityCertificate(t.TempDir(), time.Now(), rand.Reader, false)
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
