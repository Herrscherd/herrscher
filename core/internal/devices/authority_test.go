package devices_test

import (
	"bytes"
	"context"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/devices"
)

func TestTheAuthorityIsKeptAcrossLoadsAndItsSecretsStayPrivate(t *testing.T) {
	stateDir := t.TempDir()
	if err := os.Chmod(stateDir, 0o750); err != nil {
		t.Fatal(err)
	}
	first, _, err := loadListener(stateDir, epochInstant(), rand.Reader, false, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	csr, _ := requestFor(t, elliptic.P256())
	cert, err := first.SignClient(csr, mustDeviceID(t), epochInstant(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := loadListener(stateDir, epochInstant().Add(time.Hour), rand.Reader, true, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := second.VerifyClient(cert, epochInstant().Add(time.Hour)); err != nil {
		t.Fatalf("a reload must keep the authority that signed the certificate: %v", err)
	}
	assertMode(t, filepath.Join(stateDir, "devices"), 0o700)
	assertMode(t, stateDir, 0o750)
	for _, name := range []string{"authority-key.pem", "authority-cert.pem", "server-key.pem", "server-cert.pem"} {
		assertMode(t, filepath.Join(stateDir, "devices", name), 0o600)
	}
}

func TestAPartialAuthorityIsRebuiltWhenNoDeviceWasEnrolled(t *testing.T) {
	stateDir := t.TempDir()
	if _, err := loadAuthority(stateDir, epochInstant(), rand.Reader, false); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(authorityCertPath(stateDir)); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAuthority(stateDir, epochInstant(), rand.Reader, false); err != nil {
		t.Fatalf("a partial pair with no device enrolled must be rebuilt: %v", err)
	}
	if _, err := os.Stat(authorityCertPath(stateDir)); err != nil {
		t.Fatal("the rebuilt pair must be complete")
	}
}

func TestATemporaryKeyLeftByAnInterruptedWriteIsSwept(t *testing.T) {
	for _, name := range []string{"plain", "a[b", "x[y]z", "star*"} {
		t.Run(name, func(t *testing.T) {
			assertTemporaryKeyIsSwept(t, filepath.Join(t.TempDir(), name))
		})
	}
}

func assertTemporaryKeyIsSwept(t *testing.T, stateDir string) {
	t.Helper()
	if _, err := loadAuthority(stateDir, epochInstant(), rand.Reader, false); err != nil {
		t.Fatal(err)
	}
	leftover := filepath.Join(stateDir, "devices", ".authority-key.pem.123")
	if err := os.WriteFile(leftover, []byte("half a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	abandoned := time.Now().Add(-time.Hour)
	if err := os.Chtimes(leftover, abandoned, abandoned); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAuthority(stateDir, epochInstant(), rand.Reader, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(leftover); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the temporary key left by an interrupted write must be removed, stat: %v", err)
	}
}

func TestAPartialAuthorityIsRefusedOnceADeviceWasEnrolled(t *testing.T) {
	stateDir := t.TempDir()
	if _, err := loadAuthority(stateDir, epochInstant(), rand.Reader, false); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(authorityCertPath(stateDir)); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAuthority(stateDir, epochInstant(), rand.Reader, true); !errors.Is(err, devices.ErrAuthorityFiles) {
		t.Fatalf("partial pair with devices enrolled = %v, want ErrAuthorityFiles: replacing it would unpair them", err)
	}
}

func TestAnAuthorityKeyNeverFollowsASymlinkPlantedAtAGuessableName(t *testing.T) {
	stateDir := t.TempDir()
	target := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(target, []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(stateDir, "devices"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(stateDir, "devices", "authority-key.pem.tmp")); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAuthority(stateDir, epochInstant(), rand.Reader, false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "untouched" {
		t.Fatal("a planted symlink was followed and its target overwritten")
	}
}

func TestTheServerCertificateIsSignedByTheAuthority(t *testing.T) {
	stateDir := t.TempDir()
	_, server, err := loadListener(stateDir, epochInstant(), rand.Reader, false, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	caPEM, err := os.ReadFile(authorityCertPath(stateDir))
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(caPEM)
	ca, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	if _, err := server.Leaf.Verify(x509.VerifyOptions{Roots: roots, CurrentTime: epochInstant(), DNSName: "localhost", KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}); err != nil {
		t.Fatalf("the server certificate does not chain to the authority: %v", err)
	}
}

func TestASignedClientCertificateCarriesTheDeviceThirtyDaysAndIsNoAuthority(t *testing.T) {
	authority := newAuthority(t, epochInstant())
	csr, _ := requestFor(t, elliptic.P256())
	id := mustDeviceID(t)
	cert, err := authority.SignClient(csr, id, epochInstant(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if cert.Subject.CommonName != id.String() {
		t.Fatalf("common name = %q, want the device id", cert.Subject.CommonName)
	}
	if span := cert.NotAfter.Sub(epochInstant()); span < 30*24*time.Hour || span > 30*24*time.Hour+time.Hour {
		t.Fatalf("validity = %v, want about thirty days", span)
	}
	if len(cert.ExtKeyUsage) != 1 || cert.ExtKeyUsage[0] != x509.ExtKeyUsageClientAuth {
		t.Fatalf("ext key usage = %v, want client authentication only", cert.ExtKeyUsage)
	}
	if !cert.BasicConstraintsValid || cert.IsCA {
		t.Fatal("a client certificate must state explicitly that it is not a CA")
	}
}

func TestSignClientRefusesARequestWhoseSignatureDoesNotCheck(t *testing.T) {
	authority := newAuthority(t, epochInstant())
	csr, _ := requestFor(t, elliptic.P256())
	tampered, err := x509.ParseCertificateRequest(tamperLastByte(csr.Raw))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := authority.SignClient(tampered, mustDeviceID(t), epochInstant(), rand.Reader); !errors.Is(err, devices.ErrBadRequest) {
		t.Fatalf("tampered request = %v, want ErrBadRequest", err)
	}
}

func TestSignClientCertifiesAP384RequestWithTheAuthority(t *testing.T) {
	authority := newAuthority(t, epochInstant())
	csr, _ := requestFor(t, elliptic.P384())
	cert, err := authority.SignClient(csr, mustDeviceID(t), epochInstant(), rand.Reader)
	if err != nil {
		t.Fatalf("P-384 request = %v, want it certified", err)
	}
	if _, err := authority.VerifyClient(cert, epochInstant()); err != nil {
		t.Fatalf("the P-384 client certificate does not verify against its authority: %v", err)
	}
}

func TestSignClientRefusesAP384RequestWhoseSignatureDoesNotCheck(t *testing.T) {
	authority := newAuthority(t, epochInstant())
	csr, _ := requestFor(t, elliptic.P384())
	tampered, err := x509.ParseCertificateRequest(tamperLastByte(csr.Raw))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := authority.SignClient(tampered, mustDeviceID(t), epochInstant(), rand.Reader); !errors.Is(err, devices.ErrBadRequest) {
		t.Fatalf("tampered P-384 request = %v, want ErrBadRequest", err)
	}
}

func TestSignClientRefusesARequestSignedWithSHA1(t *testing.T) {
	authority := newAuthority(t, epochInstant())
	key, err := ecdsaKey(t)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject:            pkix.Name{CommonName: "phone"},
		SignatureAlgorithm: x509.ECDSAWithSHA1,
	}, key)
	if err != nil {
		t.Fatal(err)
	}
	csr, err := x509.ParseCertificateRequest(der)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := authority.SignClient(csr, mustDeviceID(t), epochInstant(), rand.Reader); !errors.Is(err, devices.ErrUnsupportedSignature) {
		t.Fatalf("SHA-1 request = %v, want ErrUnsupportedSignature", err)
	}
}

func TestVerifyClientRefusesACertificateFromAnotherAuthority(t *testing.T) {
	mine := newAuthority(t, epochInstant())
	other := newAuthority(t, epochInstant())
	csr, _ := requestFor(t, elliptic.P256())
	foreign, err := other.SignClient(csr, mustDeviceID(t), epochInstant(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mine.VerifyClient(foreign, epochInstant()); !errors.Is(err, devices.ErrUntrustedCertificate) {
		t.Fatalf("foreign certificate = %v, want ErrUntrustedCertificate", err)
	}
}

func TestVerifyClientNamesAnExpiredCertificateOfThisAuthority(t *testing.T) {
	authority := newAuthority(t, epochInstant())
	csr, _ := requestFor(t, elliptic.P256())
	cert, err := authority.SignClient(csr, mustDeviceID(t), epochInstant(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := authority.VerifyClient(cert, cert.NotAfter.Add(time.Hour)); !errors.Is(err, devices.ErrCertificateExpired) {
		t.Fatalf("expired certificate = %v, want ErrCertificateExpired", err)
	}
	if _, err := authority.VerifyClient(nil, epochInstant()); !errors.Is(err, devices.ErrUntrustedCertificate) {
		t.Fatalf("nil certificate = %v, want ErrUntrustedCertificate", err)
	}
}

func TestVerifyClientRefusesAnExpiredCertificateOfAnotherAuthority(t *testing.T) {
	mine := newAuthority(t, epochInstant())
	other := newAuthority(t, epochInstant())
	csr, _ := requestFor(t, elliptic.P256())
	foreign, err := other.SignClient(csr, mustDeviceID(t), epochInstant(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mine.VerifyClient(foreign, foreign.NotAfter.Add(time.Hour)); !errors.Is(err, devices.ErrUntrustedCertificate) {
		t.Fatalf("expired foreign certificate = %v, want ErrUntrustedCertificate", err)
	}
}

func TestAnAuthorityPastItsValidityIsRefused(t *testing.T) {
	stateDir := t.TempDir()
	if _, err := loadAuthority(stateDir, epochInstant(), rand.Reader, false); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAuthority(stateDir, epochInstant().Add(6*365*24*time.Hour), rand.Reader, false); !errors.Is(err, devices.ErrAuthorityExpired) {
		t.Fatalf("authority five years and more old = %v, want ErrAuthorityExpired", err)
	}
}

func mustDeviceID(t *testing.T) devices.DeviceID {
	t.Helper()
	id, err := devices.NewDeviceID(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func authorityCertPath(stateDir string) string {
	return filepath.Join(stateDir, "devices", "authority-cert.pem")
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("%s mode = %v, want %v", filepath.Base(path), got, want)
	}
}

func TestConcurrentLoadsOfAnAbsentAuthorityAgreeOnOneAuthority(t *testing.T) {
	stateDir := t.TempDir()
	var gate devices.AuthorityGate
	const callers = 8
	results := make(chan *devices.Authority, callers)
	errs := make(chan error, callers)
	for range callers {
		go func() {
			authority, err := gate.LoadOrCreate(context.Background(), stateDir, epochInstant(), rand.Reader, false)
			results <- authority
			errs <- err
		}()
	}
	var authorities []*devices.Authority
	for range callers {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
		authorities = append(authorities, <-results)
	}
	csr, _ := requestFor(t, elliptic.P256())
	cert, err := authorities[0].SignClient(csr, mustDeviceID(t), epochInstant(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for idx, authority := range authorities {
		if _, err := authority.VerifyClient(cert, epochInstant()); err != nil {
			t.Fatalf("caller %d holds a different authority: %v", idx, err)
		}
	}
}

func TestAnAbsentAuthorityIsNotRebuiltOnceDevicesArePaired(t *testing.T) {
	stateDir := t.TempDir()
	if _, err := loadAuthority(stateDir, epochInstant(), rand.Reader, true); !errors.Is(err, devices.ErrAuthorityMissing) {
		t.Fatalf("absent authority with devices paired = %v, want ErrAuthorityMissing", err)
	}
	if _, err := os.Stat(authorityCertPath(stateDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("nothing may be rebuilt when devices are paired")
	}
}

func TestTheServerCertificateDeclaresItsCAStatusExplicitly(t *testing.T) {
	stateDir := t.TempDir()
	_, server, err := loadListener(stateDir, epochInstant(), rand.Reader, false, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if !server.Leaf.BasicConstraintsValid || server.Leaf.IsCA {
		t.Fatal("the server certificate must state explicitly that it is not a CA")
	}
}

func TestAServerCertificateNotSignedByTheCurrentAuthorityIsReissued(t *testing.T) {
	first := t.TempDir()
	second := t.TempDir()
	if _, _, err := loadListener(first, epochInstant(), rand.Reader, false, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadListener(second, epochInstant(), rand.Reader, false, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"server-cert.pem", "server-key.pem"} {
		data, err := os.ReadFile(filepath.Join(first, "devices", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(second, "devices", name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_, server, err := loadListener(second, epochInstant(), rand.Reader, false, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	caPEM, err := os.ReadFile(authorityCertPath(second))
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(caPEM)
	ca, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	if _, err := server.Leaf.Verify(x509.VerifyOptions{Roots: roots, CurrentTime: epochInstant(), DNSName: "localhost", KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}); err != nil {
		t.Fatalf("a server certificate from another authority was kept: %v", err)
	}
}

func TestTwoGatesInOneProcessSerialiseThroughTheLockFile(t *testing.T) {
	stateDir := t.TempDir()
	const callers = 6
	results := make(chan *devices.Authority, callers)
	errs := make(chan error, callers)
	for range callers {
		go func() {
			gate := &devices.AuthorityGate{}
			authority, err := gate.LoadOrCreate(context.Background(), stateDir, epochInstant(), rand.Reader, false)
			results <- authority
			errs <- err
		}()
	}
	var authorities []*devices.Authority
	for range callers {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
		authorities = append(authorities, <-results)
	}
	csr, _ := requestFor(t, elliptic.P256())
	cert, err := authorities[0].SignClient(csr, mustDeviceID(t), epochInstant(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for idx, authority := range authorities {
		if _, err := authority.VerifyClient(cert, epochInstant()); err != nil {
			t.Fatalf("gate %d created a different authority: %v", idx, err)
		}
	}
}

func TestTheServerCertificateIsReissuedUnderTheSameAuthorityWhenTheHostChanges(t *testing.T) {
	stateDir := t.TempDir()
	authority, first, err := loadListener(stateDir, epochInstant(), rand.Reader, false, "127.0.0.2")
	if err != nil {
		t.Fatal(err)
	}
	if first.Leaf.VerifyHostname("127.0.0.2") != nil {
		t.Fatal("the server certificate must name the configured host")
	}
	moved, second, err := loadListener(stateDir, epochInstant(), rand.Reader, true, "192.0.2.10")
	if err != nil {
		t.Fatal(err)
	}
	if second.Leaf.VerifyHostname("192.0.2.10") != nil {
		t.Fatal("the reissued server certificate must name the new host")
	}
	if second.Leaf.SerialNumber.Cmp(first.Leaf.SerialNumber) == 0 {
		t.Fatal("a server certificate that does not name the new host was kept")
	}
	if !bytes.Equal(authority.AuthorityCertificate().Raw, moved.AuthorityCertificate().Raw) {
		t.Fatal("reissuing the server certificate must keep the authority, so the pin still holds")
	}
}

func TestVerifyClientRefusesTheServerCertificateOfItsOwnAuthority(t *testing.T) {
	authority, server, err := loadListener(t.TempDir(), epochInstant(), rand.Reader, false, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := authority.VerifyClient(server.Leaf, epochInstant()); !errors.Is(err, devices.ErrUntrustedCertificate) {
		t.Fatalf("the server certificate presented as a client = %v, want ErrUntrustedCertificate", err)
	}
}
