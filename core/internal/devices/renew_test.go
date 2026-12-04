package devices_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/devices"
)

const renewalDay = 24 * time.Hour

func renewalRequest(t *testing.T, key *ecdsa.PrivateKey, template x509.CertificateRequest) []byte {
	t.Helper()
	der, err := x509.CreateCertificateRequest(rand.Reader, &template, key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func TestARenewalInsideTheWindowReplacesTheCertificateAndTheOldOneStops(t *testing.T) {
	registry, authority, enrolment := pairedRegistry(t)
	at := enrolment.Certificate.NotAfter.Add(-5 * renewalDay)
	oldVerified, err := authority.VerifyClient(enrolment.Certificate, at)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der := renewalRequest(t, key, x509.CertificateRequest{Subject: pkix.Name{CommonName: "phone"}})

	renewal, err := registry.Renew(at, oldVerified, der, signerFor(authority))
	if err != nil {
		t.Fatalf("renew inside the window: %v", err)
	}
	if renewal.Device != enrolment.Device.ID {
		t.Fatalf("renewed device = %v, want %v", renewal.Device, enrolment.Device.ID)
	}
	device, found := registry.Find(enrolment.Device.ID)
	if !found {
		t.Fatal("the renewed device left the registry")
	}
	if device.Serial != renewal.Certificate.SerialNumber.Text(16) {
		t.Fatal("the record must carry the serial of the renewed certificate")
	}
	if !device.CertExpiry().Equal(renewal.Certificate.NotAfter) {
		t.Fatalf("expiry = %v, want %v", device.CertExpiry(), renewal.Certificate.NotAfter)
	}
	if _, _, authErr := registry.Authenticate(oldVerified, at); !errors.Is(authErr, devices.ErrCertificateMismatch) {
		t.Fatalf("the replaced certificate = %v, want ErrCertificateMismatch", authErr)
	}
	newVerified, err := authority.VerifyClient(renewal.Certificate, at)
	if err != nil {
		t.Fatalf("the renewed certificate does not verify: %v", err)
	}
	if _, principal, err := registry.Authenticate(newVerified, at); err != nil {
		t.Fatalf("the renewed certificate cannot authenticate: %v", err)
	} else if principal.ID != "device:"+enrolment.Device.ID.String() {
		t.Fatalf("principal = %q, want the device principal", principal.ID)
	}
}

func TestARenewalBeforeTheWindowIsRefusedWithoutChangingTheRecord(t *testing.T) {
	registry, authority, enrolment := pairedRegistry(t)
	at := enrolment.Certificate.NotAfter.Add(-11 * renewalDay)
	verified, err := authority.VerifyClient(enrolment.Certificate, at)
	if err != nil {
		t.Fatal(err)
	}
	csr, _ := requestFor(t, elliptic.P256())
	before := registry.Devices[0]

	if _, err := registry.Renew(at, verified, csr.Raw, signerFor(authority)); !errors.Is(err, devices.ErrRenewalNotDue) {
		t.Fatalf("renew before the window = %v, want ErrRenewalNotDue", err)
	}
	if registry.Devices[0] != before {
		t.Fatal("a refused renewal must not change the record")
	}
}

func TestAnExpiredCertificateCannotRenew(t *testing.T) {
	registry, authority, enrolment := pairedRegistry(t)
	verified, err := authority.VerifyClient(enrolment.Certificate, enrolment.Certificate.NotAfter)
	if err != nil {
		t.Fatal(err)
	}
	csr, _ := requestFor(t, elliptic.P256())
	after := enrolment.Certificate.NotAfter.Add(time.Second)

	if _, err := registry.Renew(after, verified, csr.Raw, signerFor(authority)); !errors.Is(err, devices.ErrCertificateExpired) {
		t.Fatalf("renew with an expired certificate = %v, want ErrCertificateExpired", err)
	}
}

func TestARevokedDeviceCannotRenew(t *testing.T) {
	registry, authority, enrolment := pairedRegistry(t)
	at := enrolment.Certificate.NotAfter.Add(-5 * renewalDay)
	verified, err := authority.VerifyClient(enrolment.Certificate, at)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Revoke(at, enrolment.Device.ID); err != nil {
		t.Fatal(err)
	}
	csr, _ := requestFor(t, elliptic.P256())

	if _, err := registry.Renew(at, verified, csr.Raw, signerFor(authority)); !errors.Is(err, devices.ErrDeviceRevoked) {
		t.Fatalf("renew of a revoked device = %v, want ErrDeviceRevoked", err)
	}
}

func TestARenewalRequestWhoseSignatureDoesNotCheckIsRefused(t *testing.T) {
	registry, authority, enrolment := pairedRegistry(t)
	at := enrolment.Certificate.NotAfter.Add(-5 * renewalDay)
	verified, err := authority.VerifyClient(enrolment.Certificate, at)
	if err != nil {
		t.Fatal(err)
	}
	csr, _ := requestFor(t, elliptic.P256())
	tampered := append([]byte(nil), csr.Raw...)
	tampered[len(tampered)-1] ^= 0xff

	if _, err := registry.Renew(at, verified, tampered, signerFor(authority)); !errors.Is(err, devices.ErrBadRequest) {
		t.Fatalf("renew with a broken signature = %v, want ErrBadRequest", err)
	}
	if registry.Devices[0].Serial != enrolment.Certificate.SerialNumber.Text(16) {
		t.Fatal("a refused renewal must keep the certificate the record holds")
	}
}

func TestARenewalIgnoresTheNameAndAddressesTheRequestAsks(t *testing.T) {
	registry, authority, enrolment := pairedRegistry(t)
	at := enrolment.Certificate.NotAfter.Add(-5 * renewalDay)
	verified, err := authority.VerifyClient(enrolment.Certificate, at)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der := renewalRequest(t, key, x509.CertificateRequest{
		Subject:  pkix.Name{CommonName: "someone-else"},
		DNSNames: []string{"attacker.example"},
	})

	renewal, err := registry.Renew(at, verified, der, signerFor(authority))
	if err != nil {
		t.Fatalf("renew: %v", err)
	}
	if renewal.Certificate.Subject.CommonName != enrolment.Device.ID.String() {
		t.Fatalf("common name = %q, want the authenticated device id", renewal.Certificate.Subject.CommonName)
	}
	if len(renewal.Certificate.DNSNames) != 0 {
		t.Fatalf("the requested names were signed: %v", renewal.Certificate.DNSNames)
	}
}

func TestRenewalDueIsTheLastThirdOfTheValidity(t *testing.T) {
	expiry := epochInstant().Add(30 * renewalDay)
	cases := []struct {
		name string
		at   time.Time
		due  bool
	}{
		{"just before the window", expiry.Add(-10*renewalDay - time.Second), false},
		{"at the start of the window", expiry.Add(-10 * renewalDay), true},
		{"inside the window", expiry.Add(-renewalDay), true},
		{"at the expiry", expiry, false},
		{"after the expiry", expiry.Add(renewalDay), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := devices.RenewalDue(expiry, tc.at); got != tc.due {
				t.Fatalf("RenewalDue = %v, want %v", got, tc.due)
			}
		})
	}
}

func TestCertStateNamesTheValidRenewalDueAndExpiredStates(t *testing.T) {
	device := devices.Device{CreatedAt: epochInstant(), CertExpiresAt: epochInstant().Add(30 * renewalDay)}
	cases := []struct {
		at   time.Time
		want devices.CertState
	}{
		{epochInstant(), devices.CertValid},
		{device.CertExpiresAt.Add(-11 * renewalDay), devices.CertValid},
		{device.CertExpiresAt.Add(-renewalDay), devices.CertRenewalDue},
		{device.CertExpiresAt, devices.CertExpired},
	}
	for _, tc := range cases {
		if got := device.CertStateAt(tc.at); got != tc.want {
			t.Fatalf("CertStateAt(%v) = %v, want %v", tc.at, got, tc.want)
		}
	}
}

func TestARecordWrittenBeforeExpiriesWereKeptExpiresThirtyDaysAfterEnrolment(t *testing.T) {
	legacy := []byte(`{"createdAt":"2026-11-26T09:00:00Z","lastSeen":"2026-11-27T09:00:00Z","fingerprint":"abc","serial":"1"}`)
	var device devices.Device
	if err := json.Unmarshal(legacy, &device); err != nil {
		t.Fatal(err)
	}
	want := epochInstant().Add(30 * renewalDay)
	if got := device.CertExpiry(); !got.Equal(want) {
		t.Fatalf("legacy expiry = %v, want %v", got, want)
	}
	if got := device.CertStateAt(epochInstant()); got != devices.CertValid {
		t.Fatalf("legacy state = %v, want valid", got)
	}
}

func renewUntilLimit(t *testing.T, registry *devices.Registry, authority *devices.Authority, certificate *x509.Certificate, limit time.Time) *x509.Certificate {
	t.Helper()
	for certificate.NotAfter.Before(limit) {
		at := certificate.NotAfter.Add(-5 * renewalDay)
		verified, err := authority.VerifyClient(certificate, at)
		if err != nil {
			t.Fatal(err)
		}
		csr, _ := requestFor(t, elliptic.P256())
		renewal, err := registry.Renew(at, verified, csr.Raw, signerFor(authority))
		if err != nil {
			t.Fatalf("renew inside the window: %v", err)
		}
		if renewal.Certificate.NotAfter.After(limit) {
			t.Fatalf("renewed expiry %v runs past the pairing limit %v", renewal.Certificate.NotAfter, limit)
		}
		certificate = renewal.Certificate
	}
	return certificate
}

func TestARenewalNeverRunsACertificatePastTheEndOfThePairingLifetime(t *testing.T) {
	registry, authority, enrolment := pairedRegistry(t)
	limit := registry.Devices[0].LifetimeEndsAt()

	last := renewUntilLimit(t, registry, authority, enrolment.Certificate, limit)
	if !last.NotAfter.Equal(limit) {
		t.Fatalf("the last expiry = %v, want the pairing limit %v", last.NotAfter, limit)
	}
}

func TestARenewalAfterThePairingLifetimeIsRefusedAndTheDeviceMustPairAgain(t *testing.T) {
	registry, authority, enrolment := pairedRegistry(t)
	limit := registry.Devices[0].LifetimeEndsAt()
	last := renewUntilLimit(t, registry, authority, enrolment.Certificate, limit)
	verified, err := authority.VerifyClient(last, limit.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	csr, _ := requestFor(t, elliptic.P256())

	if _, err := registry.Renew(limit.Add(time.Hour), verified, csr.Raw, signerFor(authority)); !errors.Is(err, devices.ErrCertificateExpired) {
		t.Fatalf("renew past the pairing limit = %v, want ErrCertificateExpired", err)
	}
}

func TestALegacyRecordRenewsAndGainsAnExpiryAndKeepsItsLifetime(t *testing.T) {
	registry, authority, enrolment := pairedRegistry(t)
	registry.Devices[0].CertExpiresAt = time.Time{}
	created := registry.Devices[0].CreatedAt
	at := enrolment.Certificate.NotAfter.Add(-5 * renewalDay)
	verified, err := authority.VerifyClient(enrolment.Certificate, at)
	if err != nil {
		t.Fatal(err)
	}
	csr, _ := requestFor(t, elliptic.P256())

	renewal, err := registry.Renew(at, verified, csr.Raw, signerFor(authority))
	if err != nil {
		t.Fatalf("renew a legacy record: %v", err)
	}
	device := registry.Devices[0]
	if !device.CertExpiresAt.Equal(renewal.Certificate.NotAfter) {
		t.Fatalf("the renewed record keeps expiry %v, want %v", device.CertExpiresAt, renewal.Certificate.NotAfter)
	}
	if !device.CreatedAt.Equal(created) || !device.LifetimeEndsAt().Equal(created.Add(365*renewalDay)) {
		t.Fatal("renewing a legacy record must keep the pairing date and so its lifetime")
	}
}

func TestARenewalOfAP384KeyReplacesTheCertificate(t *testing.T) {
	registry, authority, enrolment := pairedRegistryOn(t, elliptic.P384())
	at := enrolment.Certificate.NotAfter.Add(-5 * renewalDay)
	oldVerified, err := authority.VerifyClient(enrolment.Certificate, at)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der := renewalRequest(t, key, x509.CertificateRequest{Subject: pkix.Name{CommonName: "phone"}})

	renewal, err := registry.Renew(at, oldVerified, der, signerFor(authority))
	if err != nil {
		t.Fatalf("renew a P-384 device: %v", err)
	}
	if renewedKey, isECDSA := renewal.Certificate.PublicKey.(*ecdsa.PublicKey); !isECDSA || renewedKey.Curve != elliptic.P384() {
		t.Fatal("the renewed certificate must carry the P-384 key")
	}
	newVerified, err := authority.VerifyClient(renewal.Certificate, at)
	if err != nil {
		t.Fatalf("the renewed P-384 certificate does not verify: %v", err)
	}
	if _, _, authErr := registry.Authenticate(newVerified, at); authErr != nil {
		t.Fatalf("the renewed P-384 certificate cannot authenticate: %v", authErr)
	}
	if _, _, authErr := registry.Authenticate(oldVerified, at); !errors.Is(authErr, devices.ErrCertificateMismatch) {
		t.Fatalf("the replaced P-384 certificate = %v, want ErrCertificateMismatch", authErr)
	}
}
