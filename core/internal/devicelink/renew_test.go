package devicelink

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const renewalTestDay = 24 * time.Hour

func pairedTwentyFiveDaysAgo(t *testing.T) (deviceRig, *stepClock, Credentials) {
	t.Helper()
	clock := newStepClock(time.Now().Add(-25 * renewalTestDay))
	rig := newDeviceRig(t, clock.Now)
	creds, _ := rig.pairAndApprove()
	return rig, clock, creds
}

func renewalNow(clock *stepClock) {
	clock.Set(time.Now())
}

func deviceRecord(t *testing.T, rig deviceRig) devices.Device {
	t.Helper()
	registry := rig.st.DeviceRegistry()
	if len(registry.Devices) == 0 {
		t.Fatal("no device is paired")
	}
	return registry.Devices[0]
}

func TestADeviceInItsRenewalWindowGetsANewCertificateThatRunsItsRole(t *testing.T) {
	rig, clock, creds := pairedTwentyFiveDaysAgo(t)
	renewalNow(clock)

	renewed, err := Renew(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t))
	if err != nil {
		t.Fatalf("renew in the window: %v", err)
	}
	if renewed.Certificate.Leaf.SerialNumber.Cmp(creds.Certificate.Leaf.SerialNumber) == 0 {
		t.Fatal("the renewed certificate must carry a new serial")
	}
	if err := commandOver(t, renewed, rig.addr); err != nil {
		t.Fatalf("the renewed certificate must run the viewer's read verb: %v", err)
	}
	record := deviceRecord(t, rig)
	if !record.CertExpiry().Equal(renewed.Certificate.Leaf.NotAfter) {
		t.Fatalf("the record expires at %v, the renewed certificate at %v", record.CertExpiry(), renewed.Certificate.Leaf.NotAfter)
	}
}

func TestTheRenewedDeviceKeepsItsIdentifierAndTheCommonNameItAskedForIsIgnored(t *testing.T) {
	rig, clock, creds := pairedTwentyFiveDaysAgo(t)
	renewalNow(clock)
	key := newDeviceKey(t)
	csr := signedRequest(t, key, pkix.Name{CommonName: "someone-else"}, []string{"attacker.example"})

	renewed, err := renewWith(t.Context(), rig.addr, rig.pin(), creds, key, csr)
	if err != nil {
		t.Fatalf("renew: %v", err)
	}
	if renewed.Certificate.Leaf.Subject.CommonName != deviceRecord(t, rig).ID.String() {
		t.Fatalf("common name = %q, want the authenticated device id", renewed.Certificate.Leaf.Subject.CommonName)
	}
	if len(renewed.Certificate.Leaf.DNSNames) != 0 {
		t.Fatalf("the names the request asked for were signed: %v", renewed.Certificate.Leaf.DNSNames)
	}
}

func TestARenewalBeforeTheWindowIsRefusedAndChangesNothing(t *testing.T) {
	rig, clock, creds := pairedTwentyFiveDaysAgo(t)
	before := deviceRecord(t, rig)
	clock.Set(before.CertExpiry().Add(-11 * renewalTestDay))

	if _, err := Renew(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
		t.Fatalf("renew before the window = %v, want ErrDaemonRefused", err)
	}
	if after := deviceRecord(t, rig); after.Serial != before.Serial {
		t.Fatal("a refused renewal must keep the certificate the record holds")
	}
}

func TestAnExpiredCertificateCannotBeRenewed(t *testing.T) {
	rig, clock, creds := pairedTwentyFiveDaysAgo(t)
	expiry := deviceRecord(t, rig).CertExpiry()
	clock.Set(expiry.Add(time.Hour))

	if _, err := Renew(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t)); !errors.Is(err, devices.ErrCertificateExpired) {
		t.Fatalf("renew with an expired certificate = %v, want ErrCertificateExpired", err)
	}
}

func TestAnExpiredCertificateIsRefusedWithItsReasonOnTheWireOnTheRealClock(t *testing.T) {
	clock := newStepClock(time.Now().Add(-25 * renewalTestDay))
	rig := newDeviceRig(t, clock.Now)
	creds, _ := rig.pairAndApprove()
	key := newDeviceKey(t)
	issuedAt := clock.Now().Add(time.Hour)
	leaf, err := rig.authority.SignClientUntil(signedCSR(t, key), deviceRecord(t, rig).ID, issuedAt, issuedAt.Add(time.Hour), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	expired := creds
	expired.Certificate = tls.Certificate{Certificate: [][]byte{leaf.Raw}, PrivateKey: key}
	clock.Set(time.Now())

	if _, err := Dial(t.Context(), rig.addr, expired, ChannelCommand); !errors.Is(err, devices.ErrCertificateExpired) {
		t.Fatalf("an expired certificate on the real clock = %v, want ErrCertificateExpired", err)
	}
}

func TestPastTheLifetimeLimitTheCertificateIsRefusedAsExpired(t *testing.T) {
	rig, clock, creds := pairedTwentyFiveDaysAgo(t)
	clock.Set(deviceRecord(t, rig).LifetimeEndsAt().Add(time.Hour))

	if _, err := Dial(t.Context(), rig.addr, creds, ChannelCommand); !errors.Is(err, devices.ErrCertificateExpired) {
		t.Fatalf("past the lifetime limit = %v, want ErrCertificateExpired", err)
	}
}

func TestAnExpiredCertificateOfAnotherAuthorityStaysUntrustedOnTheWire(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	creds, _ := rig.pairAndApprove()
	key := newDeviceKey(t)
	past := time.Now().Add(-3 * time.Hour)
	foreign := newAuthorityFor(t, past)
	leaf, err := foreign.SignClientUntil(signedCSR(t, key), deviceRecord(t, rig).ID, past, past.Add(time.Hour), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	forged := creds
	forged.Certificate = tls.Certificate{Certificate: [][]byte{leaf.Raw}, PrivateKey: key}

	if _, err := Dial(t.Context(), rig.addr, forged, ChannelCommand); !errors.Is(err, devices.ErrUntrustedCertificate) {
		t.Fatalf("an expired certificate of another authority = %v, want ErrUntrustedCertificate", err)
	}
}

func TestTheRenewalBudgetIsSharedByEveryRoute(t *testing.T) {
	rig, clock, creds := pairedTwentyFiveDaysAgo(t)
	renewalNow(clock)
	other := listenBeside(t, rig)
	key := newDeviceKey(t)
	broken := signedRequest(t, key, pkix.Name{CommonName: "herrscher device"}, nil)
	broken[len(broken)-1] ^= 0xff
	for range renewalDeviceBurst {
		if _, err := renewWith(t.Context(), rig.addr, rig.pin(), creds, key, broken); !errors.Is(err, devices.ErrBadRequest) {
			t.Fatalf("a broken request on the first route = %v, want ErrBadRequest", err)
		}
	}
	if _, err := renewWith(t.Context(), other, rig.pin(), creds, key, broken); !errors.Is(err, devices.ErrPairingThrottled) {
		t.Fatalf("the budget spent on one route did not refuse the other = %v, want ErrPairingThrottled", err)
	}
}

func listenBeside(t *testing.T, rig deviceRig) string {
	t.Helper()
	loaded, err := loadServer(t.Context(), clitext.NewMessages(), rig.st, rig.clock, []string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	loaded.renewals = rig.listener.renewals
	socket, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return rig.serve(loaded.listen(door{kind: RouteDirect, socket: socket}, Routes{}, echoChannels{})).addr
}

func TestAGuardRefusalLeavesTheDeviceBudgetIntact(t *testing.T) {
	limiter := newRenewalLimiter()
	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	for range renewalGuardBurst {
		id, err := devices.NewDeviceID(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		limiter.take(id, at)
	}
	device, err := devices.NewDeviceID(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if limiter.take(device, at) {
		t.Fatal("the guard was exhausted but a renewal was allowed")
	}
	for step := range renewalDeviceBurst {
		if !limiter.take(device, at.Add(time.Duration(step+1)*renewalGuardRefill)) {
			t.Fatalf("the guard refusal spent the device budget: attempt %d refused", step+1)
		}
	}
}

func TestARevokedDeviceCannotBeRenewed(t *testing.T) {
	rig, clock, creds := pairedTwentyFiveDaysAgo(t)
	renewalNow(clock)
	id := deviceRecord(t, rig).ID
	rig.revoke(id)

	if _, err := Renew(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t)); !errors.Is(err, devices.ErrDeviceRevoked) {
		t.Fatalf("renew of a revoked device = %v, want ErrDeviceRevoked", err)
	}
}

func TestARenewalRequestWhoseSignatureDoesNotCheckIsRefused(t *testing.T) {
	rig, clock, creds := pairedTwentyFiveDaysAgo(t)
	renewalNow(clock)
	key := newDeviceKey(t)
	csr := signedRequest(t, key, pkix.Name{CommonName: "herrscher device"}, nil)
	csr[len(csr)-1] ^= 0xff

	if _, err := renewWith(t.Context(), rig.addr, rig.pin(), creds, key, csr); !errors.Is(err, devices.ErrBadRequest) {
		t.Fatalf("renew with a broken signature = %v, want ErrBadRequest", err)
	}
}

func TestTheOldCertificateStopsAuthenticatingAndItsOpenConnectionIsClosed(t *testing.T) {
	rig, clock, creds := pairedTwentyFiveDaysAgo(t)
	open, err := Dial(t.Context(), rig.addr, creds, ChannelCommand)
	if err != nil {
		t.Fatalf("DialDevice before the renewal: %v", err)
	}
	defer obs.CloseRead(open)
	renewalNow(clock)

	if _, err := Renew(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t)); err != nil {
		t.Fatalf("renew: %v", err)
	}
	if _, err := Dial(t.Context(), rig.addr, creds, ChannelCommand); !errors.Is(err, devices.ErrCertificateMismatch) {
		t.Fatalf("the replaced certificate = %v, want ErrCertificateMismatch", err)
	}
	if err := waitForClose(open); err != nil {
		t.Fatalf("the connection opened with the replaced certificate was not closed: %v", err)
	}
}

func TestAttemptsOutsideTheWindowNeverUseUpTheBudgetOfTheDevice(t *testing.T) {
	rig, clock, creds := pairedTwentyFiveDaysAgo(t)
	clock.Set(deviceRecord(t, rig).CertExpiry().Add(-11 * renewalTestDay))
	for range renewalDeviceBurst + 2 {
		if _, err := Renew(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
			t.Fatalf("an attempt before the window = %v, want ErrDaemonRefused", err)
		}
	}
	renewalNow(clock)
	if _, err := Renew(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t)); err != nil {
		t.Fatalf("renew in the window after refused attempts: %v", err)
	}
}

func TestADeviceInItsWindowExhaustsItsOwnRenewalBudget(t *testing.T) {
	rig, clock, creds := pairedTwentyFiveDaysAgo(t)
	renewalNow(clock)
	key := newDeviceKey(t)
	broken := signedRequest(t, key, pkix.Name{CommonName: "herrscher device"}, nil)
	broken[len(broken)-1] ^= 0xff
	for range renewalDeviceBurst {
		if _, err := renewWith(t.Context(), rig.addr, rig.pin(), creds, key, broken); !errors.Is(err, devices.ErrBadRequest) {
			t.Fatalf("a broken request in the window = %v, want ErrBadRequest", err)
		}
	}
	if _, err := renewWith(t.Context(), rig.addr, rig.pin(), creds, key, broken); !errors.Is(err, devices.ErrPairingThrottled) {
		t.Fatalf("the attempt past the device budget = %v, want ErrPairingThrottled", err)
	}
}

func TestADeviceOutsideItsWindowDoesNotThrottleAnotherDeviceInItsWindow(t *testing.T) {
	rig, clock, inWindow := pairedTwentyFiveDaysAgo(t)
	clock.Set(time.Now().Add(-10 * renewalTestDay))
	outside, _ := rig.pairAndApprove()
	renewalNow(clock)
	for range renewalDeviceBurst + 2 {
		if _, err := Renew(t.Context(), rig.addr, rig.pin(), outside, newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
			t.Fatalf("the device outside its window = %v, want ErrDaemonRefused", err)
		}
	}
	if _, err := Renew(t.Context(), rig.addr, rig.pin(), inWindow, newDeviceKey(t)); err != nil {
		t.Fatalf("the device in its window was throttled by another device: %v", err)
	}
}

func TestTheRenewalGuardCapsAllDevicesTogether(t *testing.T) {
	limiter := newRenewalLimiter()
	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	for range renewalGuardBurst {
		id, err := devices.NewDeviceID(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if !limiter.take(id, at) {
			t.Fatal("a device within the guard was refused")
		}
	}
	id, err := devices.NewDeviceID(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if limiter.take(id, at) {
		t.Fatal("the guard did not cap the renewals of all devices")
	}
}

func TestTheRenewalLimiterForgetsDevicesWhoseBudgetIsBackAtFull(t *testing.T) {
	limiter := newRenewalLimiter()
	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	first, err := devices.NewDeviceID(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	second, err := devices.NewDeviceID(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	limiter.take(first, at)
	limiter.take(second, at.Add(renewalDeviceRefill))
	if len(limiter.devices) != 1 {
		t.Fatalf("tracked devices = %d, want only the one still spending its budget", len(limiter.devices))
	}
}

func TestTheReplacedCertificateStopsAuthenticatingWhenTheSameKeyRenews(t *testing.T) {
	rig, clock, creds := pairedTwentyFiveDaysAgo(t)
	open, err := Dial(t.Context(), rig.addr, creds, ChannelCommand)
	if err != nil {
		t.Fatalf("DialDevice before the renewal: %v", err)
	}
	defer obs.CloseRead(open)
	renewalNow(clock)
	key, isECDSA := creds.Certificate.PrivateKey.(*ecdsa.PrivateKey)
	if !isECDSA {
		t.Fatal("the device credentials must carry an ECDSA key")
	}

	if _, err := Renew(t.Context(), rig.addr, rig.pin(), creds, key); err != nil {
		t.Fatalf("renew with the same key: %v", err)
	}
	if _, err := Dial(t.Context(), rig.addr, creds, ChannelCommand); !errors.Is(err, devices.ErrCertificateMismatch) {
		t.Fatalf("the replaced certificate under the same key = %v, want ErrCertificateMismatch", err)
	}
	if err := waitForClose(open); err != nil {
		t.Fatalf("the connection opened with the replaced certificate was not closed: %v", err)
	}
}

func TestTheClientRefusesADaemonWhoseAuthorityIsNotThePinnedOne(t *testing.T) {
	rig, clock, creds := pairedTwentyFiveDaysAgo(t)
	renewalNow(clock)
	before := deviceRecord(t, rig)
	other := newAuthorityFor(t, clock.Now())
	wrong := devices.PinOf(other.AuthorityCertificate())

	if _, err := Renew(t.Context(), rig.addr, wrong, creds, newDeviceKey(t)); err == nil {
		t.Fatal("a daemon whose authority is not the pinned one was trusted")
	}
	if after := deviceRecord(t, rig); after.Serial != before.Serial {
		t.Fatal("the renewal reached the daemon despite the authority mismatch")
	}
}

func TestTheClientRefusesARenewedCertificateNotIssuedByThePinnedAuthority(t *testing.T) {
	rig, clock, _ := pairedTwentyFiveDaysAgo(t)
	pinned := rig.authority
	forger := newAuthorityFor(t, clock.Now())
	key := newDeviceKey(t)
	forged, err := forger.SignClient(signedCSR(t, key), deviceRecord(t, rig).ID, clock.Now(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	reply := deviceReply{Status: statusIssued, Certificate: forged.Raw, Authority: pinned.AuthorityCertificate().Raw}

	if _, err := credentialsFrom(reply, rig.pin(), key, clock.Now()); !errors.Is(err, devices.ErrUntrustedCertificate) {
		t.Fatalf("a certificate the pinned authority did not sign = %v, want ErrUntrustedCertificate", err)
	}
}

func TestTheRenewalPredicateSaysWhenToRenew(t *testing.T) {
	rig, clock, creds := pairedTwentyFiveDaysAgo(t)
	expiry := deviceRecord(t, rig).CertExpiry()
	if creds.RenewalDue(clock.Now()) {
		t.Fatal("a certificate issued twenty-five days ago is inside its window only from day twenty")
	}
	if !creds.RenewalDue(expiry.Add(-renewalTestDay)) {
		t.Fatal("a certificate one day from expiry must be due for renewal")
	}
	if creds.RenewalDue(expiry.Add(time.Second)) {
		t.Fatal("an expired certificate is not renewed in place")
	}
}

func signedCSR(t *testing.T, key *ecdsa.PrivateKey) *x509.CertificateRequest {
	t.Helper()
	csr, err := x509.ParseCertificateRequest(signedRequest(t, key, pkix.Name{CommonName: "herrscher device"}, nil))
	if err != nil {
		t.Fatal(err)
	}
	return csr
}

func signedRequest(t *testing.T, key *ecdsa.PrivateKey, subject pkix.Name, dnsNames []string) []byte {
	t.Helper()
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: subject, DNSNames: dnsNames}, key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func newAuthorityFor(t *testing.T, now time.Time) *devices.Authority {
	t.Helper()
	authority, err := (&devices.AuthorityGate{}).LoadOrCreate(context.Background(), t.TempDir(), now, rand.Reader, false)
	if err != nil {
		t.Fatal(err)
	}
	return authority
}

func waitForClose(conn net.Conn) error {
	if err := conn.SetReadDeadline(time.Now().Add(deviceTestTimeout)); err != nil {
		return err
	}
	var buf [1]byte
	_, err := conn.Read(buf[:])
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		return errors.New("the connection stayed open")
	}
	return nil
}

func TestADeviceWithAP384KeyPairsAndRenewsWithTheSameKey(t *testing.T) {
	clock := newStepClock(time.Now().Add(-25 * renewalTestDay))
	rig := newDeviceRig(t, clock.Now)
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	creds, _ := rig.pairAndApproveWith(key)
	if leafKey, isECDSA := creds.Certificate.Leaf.PublicKey.(*ecdsa.PublicKey); !isECDSA || leafKey.Curve != elliptic.P384() {
		t.Fatal("the paired certificate must carry the P-384 key")
	}
	renewalNow(clock)

	renewed, err := Renew(t.Context(), rig.addr, rig.pin(), creds, key)
	if err != nil {
		t.Fatalf("renew a P-384 device in the window: %v", err)
	}
	if leafKey, isECDSA := renewed.Certificate.Leaf.PublicKey.(*ecdsa.PublicKey); !isECDSA || leafKey.Curve != elliptic.P384() {
		t.Fatal("the renewed certificate must carry the P-384 key")
	}
	if err := commandOver(t, renewed, rig.addr); err != nil {
		t.Fatalf("the renewed P-384 certificate must run the observer's read verb: %v", err)
	}
}
