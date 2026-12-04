package host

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
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/devices"
)

const renewalTestDay = 24 * time.Hour

type stepClock struct {
	mu  sync.Mutex
	now time.Time
}

func newStepClock(at time.Time) *stepClock {
	return &stepClock{now: at}
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *stepClock) Set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = at
}

func pairedTwentyFiveDaysAgo(t *testing.T) (deviceRig, *stepClock, DeviceCredentials) {
	t.Helper()
	clock := newStepClock(time.Now().Add(-25 * renewalTestDay))
	rig := newDeviceRig(t, clock.Now)
	creds, _ := rig.pairAndApprove("observer")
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

	renewed, err := RenewDevice(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t))
	if err != nil {
		t.Fatalf("renew in the window: %v", err)
	}
	if renewed.Certificate.Leaf.SerialNumber.Cmp(creds.Certificate.Leaf.SerialNumber) == 0 {
		t.Fatal("the renewed certificate must carry a new serial")
	}
	if resp := deviceCommand(t, renewed, rig.addr, "schedule", "list"); resp.Err != nil {
		t.Fatalf("the renewed certificate must run the observer's read verb: %v", *resp.Err)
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

	if _, err := RenewDevice(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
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

	if _, err := RenewDevice(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t)); !errors.Is(err, devices.ErrCertificateExpired) {
		t.Fatalf("renew with an expired certificate = %v, want ErrCertificateExpired", err)
	}
}

func TestAnExpiredCertificateIsRefusedWithItsReasonOnTheWireOnTheRealClock(t *testing.T) {
	clock := newStepClock(time.Now().Add(-25 * renewalTestDay))
	rig := newDeviceRig(t, clock.Now)
	creds, _ := rig.pairAndApprove("observer")
	key := newDeviceKey(t)
	issuedAt := clock.Now().Add(time.Hour)
	leaf, err := rig.listener.authority.SignClientUntil(signedCSR(t, key), deviceRecord(t, rig).ID, issuedAt, issuedAt.Add(time.Hour), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	expired := creds
	expired.Certificate = tls.Certificate{Certificate: [][]byte{leaf.Raw}, PrivateKey: key}
	clock.Set(time.Now())

	if _, err := DialDevice(t.Context(), rig.addr, expired, DeviceChannelCommand); !errors.Is(err, devices.ErrCertificateExpired) {
		t.Fatalf("an expired certificate on the real clock = %v, want ErrCertificateExpired", err)
	}
}

func TestPastTheLifetimeLimitTheCertificateIsRefusedAsExpired(t *testing.T) {
	rig, clock, creds := pairedTwentyFiveDaysAgo(t)
	clock.Set(deviceRecord(t, rig).LifetimeEndsAt().Add(time.Hour))

	if _, err := DialDevice(t.Context(), rig.addr, creds, DeviceChannelCommand); !errors.Is(err, devices.ErrCertificateExpired) {
		t.Fatalf("past the lifetime limit = %v, want ErrCertificateExpired", err)
	}
}

func TestAnExpiredCertificateOfAnotherAuthorityStaysUntrustedOnTheWire(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	creds, _ := rig.pairAndApprove("observer")
	key := newDeviceKey(t)
	past := time.Now().Add(-3 * time.Hour)
	foreign := newAuthorityFor(t, past)
	leaf, err := foreign.SignClientUntil(signedCSR(t, key), deviceRecord(t, rig).ID, past, past.Add(time.Hour), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	forged := creds
	forged.Certificate = tls.Certificate{Certificate: [][]byte{leaf.Raw}, PrivateKey: key}

	if _, err := DialDevice(t.Context(), rig.addr, forged, DeviceChannelCommand); !errors.Is(err, devices.ErrUntrustedCertificate) {
		t.Fatalf("an expired certificate of another authority = %v, want ErrUntrustedCertificate", err)
	}
}

func TestTheRenewalBudgetIsSharedByEveryRoute(t *testing.T) {
	rig, clock, creds := pairedTwentyFiveDaysAgo(t)
	renewalNow(clock)
	other := listenBeside(t, rig, clock.Now)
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
	if err := rig.st.UpdateDevices(clock.Now(), func(registry *devices.Registry) error {
		return registry.Revoke(clock.Now(), id)
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := RenewDevice(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t)); !errors.Is(err, devices.ErrDeviceRevoked) {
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
	open, err := DialDevice(t.Context(), rig.addr, creds, DeviceChannelCommand)
	if err != nil {
		t.Fatalf("DialDevice before the renewal: %v", err)
	}
	defer closeRead(open)
	renewalNow(clock)

	if _, err := RenewDevice(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t)); err != nil {
		t.Fatalf("renew: %v", err)
	}
	if _, err := DialDevice(t.Context(), rig.addr, creds, DeviceChannelCommand); !errors.Is(err, devices.ErrCertificateMismatch) {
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
		if _, err := RenewDevice(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
			t.Fatalf("an attempt before the window = %v, want ErrDaemonRefused", err)
		}
	}
	renewalNow(clock)
	if _, err := RenewDevice(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t)); err != nil {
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
	outside, _ := rig.pairAndApprove("observer")
	renewalNow(clock)
	for range renewalDeviceBurst + 2 {
		if _, err := RenewDevice(t.Context(), rig.addr, rig.pin(), outside, newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
			t.Fatalf("the device outside its window = %v, want ErrDaemonRefused", err)
		}
	}
	if _, err := RenewDevice(t.Context(), rig.addr, rig.pin(), inWindow, newDeviceKey(t)); err != nil {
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
	open, err := DialDevice(t.Context(), rig.addr, creds, DeviceChannelCommand)
	if err != nil {
		t.Fatalf("DialDevice before the renewal: %v", err)
	}
	defer closeRead(open)
	renewalNow(clock)
	key, isECDSA := creds.Certificate.PrivateKey.(*ecdsa.PrivateKey)
	if !isECDSA {
		t.Fatal("the device credentials must carry an ECDSA key")
	}

	if _, err := RenewDevice(t.Context(), rig.addr, rig.pin(), creds, key); err != nil {
		t.Fatalf("renew with the same key: %v", err)
	}
	if _, err := DialDevice(t.Context(), rig.addr, creds, DeviceChannelCommand); !errors.Is(err, devices.ErrCertificateMismatch) {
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

	if _, err := RenewDevice(t.Context(), rig.addr, wrong, creds, newDeviceKey(t)); err == nil {
		t.Fatal("a daemon whose authority is not the pinned one was trusted")
	}
	if after := deviceRecord(t, rig); after.Serial != before.Serial {
		t.Fatal("the renewal reached the daemon despite the authority mismatch")
	}
}

func TestTheClientRefusesARenewedCertificateNotIssuedByThePinnedAuthority(t *testing.T) {
	rig, clock, _ := pairedTwentyFiveDaysAgo(t)
	pinned := rig.listener.authority
	forger := newAuthorityFor(t, clock.Now())
	key := newDeviceKey(t)
	forged, err := forger.SignClient(signedCSR(t, key), deviceRecord(t, rig).ID, clock.Now(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	reply := deviceReply{Status: deviceStatusIssued, Certificate: forged.Raw, Authority: pinned.AuthorityCertificate().Raw}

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

func TestTheDeviceListingShowsThePairingLimitAndMarksItWhenItNears(t *testing.T) {
	rig, _, _ := pairedTwentyFiveDaysAgo(t)
	record := deviceRecord(t, rig)
	names := rig.st.RoleNames()
	limit := record.LifetimeEndsAt()
	far := listingOf(&devices.Registry{Devices: []devices.Device{record}}, names, limit.Add(-100*renewalTestDay))
	if out := renderDeviceListing(clitext.NewMessages(), i18n.English, far); !strings.Contains(out, "pairing limit "+limit.Format(time.RFC3339)) {
		t.Fatalf("listing lacks the pairing limit:\n%s", out)
	}
	near := listingOf(&devices.Registry{Devices: []devices.Device{record}}, names, limit.Add(-renewalTestDay))
	if out := renderDeviceListing(clitext.NewMessages(), i18n.English, near); !strings.Contains(out, "pairing limit "+limit.Format(time.RFC3339)+", approaching") {
		t.Fatalf("listing does not mark the pairing limit as near:\n%s", out)
	}
}

func TestTheDeviceListingStatesEachCertificateStateInItsOwnSentence(t *testing.T) {
	rig, _, _ := pairedTwentyFiveDaysAgo(t)
	record := deviceRecord(t, rig)
	names := rig.st.RoleNames()
	expiry := record.CertExpiry().Format(time.RFC3339)
	cases := []struct {
		name string
		at   time.Time
		lang i18n.Language
		want string
	}{
		{"valid", record.CertExpiry().Add(-11 * renewalTestDay), i18n.English, "certificate valid until " + expiry},
		{"due", record.CertExpiry().Add(-renewalTestDay), i18n.English, "certificate due for renewal, expires " + expiry},
		{"expired", record.CertExpiry().Add(time.Hour), i18n.English, "certificate expired on " + expiry + ", a new pairing is required"},
		{"valid in French", record.CertExpiry().Add(-11 * renewalTestDay), i18n.French, "certificat valide jusqu'au " + expiry},
		{"due in French", record.CertExpiry().Add(-renewalTestDay), i18n.French, "certificat à renouveler, expire le " + expiry},
		{"expired in French", record.CertExpiry().Add(time.Hour), i18n.French, "certificat a expiré le " + expiry + ", un nouvel appairage est requis"},
	}
	for _, tc := range cases {
		listing := listingOf(&devices.Registry{Devices: []devices.Device{record}}, names, tc.at)
		out := renderDeviceListing(clitext.NewMessages(), tc.lang, listing)
		if !strings.Contains(out, tc.want) {
			t.Fatalf("%s: listing lacks %q:\n%s", tc.name, tc.want, out)
		}
	}
}

func TestACertificateRecordedBeforeExpiriesWereKeptStillListsItsExpiry(t *testing.T) {
	rig, _, _ := pairedTwentyFiveDaysAgo(t)
	legacy := deviceRecord(t, rig)
	legacy.CertExpiresAt = time.Time{}
	want := legacy.CreatedAt.Add(30 * renewalTestDay)
	out := renderDeviceListing(clitext.NewMessages(), i18n.English, listingOf(&devices.Registry{Devices: []devices.Device{legacy}}, rig.st.RoleNames(), legacy.CreatedAt))
	if !strings.Contains(out, want.Format(time.RFC3339)) {
		t.Fatalf("legacy listing does not show the thirty-day expiry %v:\n%s", want, out)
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

func listenBeside(t *testing.T, rig deviceRig, clock func() time.Time) string {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	server, err := loadDeviceServer(ctx, newHostMessages(), rig.st, clock, []string{"127.0.0.1"})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	server.renewals = rig.listener.renewals
	tcp, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	listener := server.listen(tcp, nil)
	released := serveDevices(ctx, listener, rig.hub)
	t.Cleanup(func() {
		cancel()
		<-released
	})
	return tcp.Addr().String()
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
	creds, _ := rig.pairAndApproveWith("observer", key)
	if leafKey, isECDSA := creds.Certificate.Leaf.PublicKey.(*ecdsa.PublicKey); !isECDSA || leafKey.Curve != elliptic.P384() {
		t.Fatal("the paired certificate must carry the P-384 key")
	}
	renewalNow(clock)

	renewed, err := RenewDevice(t.Context(), rig.addr, rig.pin(), creds, key)
	if err != nil {
		t.Fatalf("renew a P-384 device in the window: %v", err)
	}
	if leafKey, isECDSA := renewed.Certificate.Leaf.PublicKey.(*ecdsa.PublicKey); !isECDSA || leafKey.Curve != elliptic.P384() {
		t.Fatal("the renewed certificate must carry the P-384 key")
	}
	if resp := deviceCommand(t, renewed, rig.addr, "schedule", "list"); resp.Err != nil {
		t.Fatalf("the renewed P-384 certificate must run the observer's read verb: %v", *resp.Err)
	}
}
