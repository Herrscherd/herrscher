package devices_test

import (
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/devices"
)

func TestAnAuthorityPinReadsBackFromItsDisplay(t *testing.T) {
	authority := newAuthority(t, epochInstant())
	pin := devices.PinOf(authority.AuthorityCertificate())
	for _, typed := range []string{pin.String(), strings.ToUpper(strings.ReplaceAll(pin.String(), " ", "")), strings.ReplaceAll(pin.String(), " ", ":")} {
		parsed, err := devices.ParseAuthorityPin(typed)
		if err != nil {
			t.Fatalf("ParseAuthorityPin(%q): %v", typed, err)
		}
		if !parsed.Matches(authority.AuthorityCertificate()) {
			t.Fatalf("the pin typed as %q no longer matches its authority", typed)
		}
	}
}

func TestAMalformedAuthorityPinIsRefused(t *testing.T) {
	if _, err := devices.ParseAuthorityPin("abcd ef"); !errors.Is(err, devices.ErrMalformedPin) {
		t.Fatalf("a short pin = %v, want ErrMalformedPin", err)
	}
}

func TestVerifyDaemonRefusesAnAuthorityOtherThanThePin(t *testing.T) {
	pinned := newAuthority(t, epochInstant())
	other := newAuthority(t, epochInstant())
	request, _ := requestFor(t, elliptic.P256())
	server, err := other.SignClient(request, mustDeviceID(t), epochInstant(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pin := devices.PinOf(pinned.AuthorityCertificate())
	presented := []*x509.Certificate{server, other.AuthorityCertificate()}
	if _, err := devices.VerifyDaemon(pin, "127.0.0.1", presented, epochInstant()); !errors.Is(err, devices.ErrAuthorityPinMismatch) {
		t.Fatalf("a daemon under another authority = %v, want ErrAuthorityPinMismatch", err)
	}
}

func TestVerifyIssuedRefusesACertificateForAnotherKey(t *testing.T) {
	authority := newAuthority(t, epochInstant())
	request, _ := requestFor(t, elliptic.P256())
	cert, err := authority.SignClient(request, mustDeviceID(t), epochInstant(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := requestFor(t, elliptic.P256())
	if err := devices.VerifyIssued(authority.AuthorityCertificate(), cert, other.RawSubjectPublicKeyInfo, epochInstant()); !errors.Is(err, devices.ErrCertificateMismatch) {
		t.Fatalf("a certificate for another key = %v, want ErrCertificateMismatch", err)
	}
}
