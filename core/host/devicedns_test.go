package host

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/hashicorp/mdns"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/discovery"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const announcedFingerprintForTest = "0123456789abcdef"

type fakeResponder struct {
	shutdowns int
}

func (f *fakeResponder) Shutdown() error {
	f.shutdowns++
	return nil
}

type fakeStarter struct {
	calls   int
	err     error
	servers []*fakeResponder
}

func (f *fakeStarter) start(*mdns.MDNSService) (announceResponder, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	server := &fakeResponder{}
	f.servers = append(f.servers, server)
	return server, nil
}

func fakeZone() (*mdns.MDNSService, error) {
	return discovery.Announcement(announcedFingerprintForTest, 7443, []net.IP{net.ParseIP("192.0.2.30")})
}

func announcerUnderTest(t *testing.T, enabled bool, zone announceZone, starter *fakeStarter) (*dnssdAnnouncer, *state.State) {
	t.Helper()
	st, err := state.LoadState(t.TempDir() + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	return newDNSSDAnnouncer(st, enabled, zone, starter.start), st
}

func openTestWindow(t *testing.T, st *state.State, now time.Time) devices.PairingCode {
	t.Helper()
	var code devices.PairingCode
	err := st.UpdateDevices(now, func(registry *devices.Registry) error {
		opened, openErr := registry.OpenWindow(now, "laptop", authz.RoleApprover, rand.Reader)
		code = opened
		return openErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func TestTheAnnouncementStaysOffWithoutAPairingWindow(t *testing.T) {
	starter := &fakeStarter{}
	announcer, _ := announcerUnderTest(t, true, fakeZone, starter)
	if err := announcer.Reconcile(time.Now()); err != nil {
		t.Fatalf("no window: %v", err)
	}
	if starter.calls != 0 {
		t.Fatalf("announced %d times with no window open", starter.calls)
	}
}

func TestTheAnnouncementOpensWhenAWindowOpens(t *testing.T) {
	now := time.Now()
	starter := &fakeStarter{}
	announcer, st := announcerUnderTest(t, true, fakeZone, starter)
	openTestWindow(t, st, now)
	if err := announcer.Reconcile(now); err != nil {
		t.Fatalf("open window: %v", err)
	}
	if starter.calls != 1 {
		t.Fatalf("started %d times, want 1", starter.calls)
	}
}

func TestTheAnnouncementClosesWhenTheWindowExpires(t *testing.T) {
	now := time.Now()
	starter := &fakeStarter{}
	announcer, st := announcerUnderTest(t, true, fakeZone, starter)
	openTestWindow(t, st, now)
	if err := announcer.Reconcile(now); err != nil {
		t.Fatal(err)
	}
	if err := announcer.Reconcile(now.Add(9 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if starter.servers[0].shutdowns != 0 {
		t.Fatal("closed before the window expired")
	}
	if err := announcer.Reconcile(now.Add(10 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if starter.servers[0].shutdowns != 1 {
		t.Fatalf("shutdowns %d after expiry, want 1", starter.servers[0].shutdowns)
	}
}

func TestTheAnnouncementClosesWhenTheCodeIsConsumedOrDenied(t *testing.T) {
	now := time.Now()
	starter := &fakeStarter{}
	announcer, st := announcerUnderTest(t, true, fakeZone, starter)
	code := openTestWindow(t, st, now)
	if err := announcer.Reconcile(now); err != nil {
		t.Fatal(err)
	}
	err := st.UpdateDevices(now, func(registry *devices.Registry) error {
		return registry.Deny(now, code)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := announcer.Reconcile(now); err != nil {
		t.Fatal(err)
	}
	if starter.servers[0].shutdowns != 1 {
		t.Fatalf("shutdowns %d after the code was denied, want 1", starter.servers[0].shutdowns)
	}
}

func TestTheSettingKeepsTheAnnouncementOff(t *testing.T) {
	now := time.Now()
	starter := &fakeStarter{}
	announcer, st := announcerUnderTest(t, false, fakeZone, starter)
	openTestWindow(t, st, now)
	if err := announcer.Reconcile(now); !errors.Is(err, errAnnounceDisabled) {
		t.Fatalf("got %v, want errAnnounceDisabled", err)
	}
	if starter.calls != 0 {
		t.Fatalf("announced %d times with deviceAnnounce off", starter.calls)
	}
}

func TestAnAnnouncementWithoutADirectListenerSaysSo(t *testing.T) {
	now := time.Now()
	starter := &fakeStarter{}
	announcer, st := announcerUnderTest(t, true, nil, starter)
	openTestWindow(t, st, now)
	if err := announcer.Reconcile(now); !errors.Is(err, errAnnounceNoDirect) {
		t.Fatalf("got %v, want errAnnounceNoDirect", err)
	}
	if starter.calls != 0 {
		t.Fatal("announced without a direct listener")
	}
}

func TestAFailedMulticastStartIsReportedAndNotRetriedInTheSameWindow(t *testing.T) {
	now := time.Now()
	starter := &fakeStarter{err: errors.New("port 5353 taken")}
	announcer, st := announcerUnderTest(t, true, fakeZone, starter)
	openTestWindow(t, st, now)
	if err := announcer.Reconcile(now); !errors.Is(err, errAnnounceStart) {
		t.Fatalf("got %v, want errAnnounceStart", err)
	}
	if err := announcer.Reconcile(now.Add(time.Second)); !errors.Is(err, errAnnounceStart) {
		t.Fatalf("second check got %v, want errAnnounceStart", err)
	}
	if starter.calls != 1 {
		t.Fatalf("retried within the same window: %d attempts", starter.calls)
	}
}

func TestAFailedStartIsTriedAgainInANewWindow(t *testing.T) {
	now := time.Now()
	starter := &fakeStarter{err: errors.New("no interface")}
	announcer, st := announcerUnderTest(t, true, fakeZone, starter)
	code := openTestWindow(t, st, now)
	if err := announcer.Reconcile(now); !errors.Is(err, errAnnounceStart) {
		t.Fatalf("first attempt got %v, want errAnnounceStart", err)
	}
	if err := st.UpdateDevices(now, func(registry *devices.Registry) error { return registry.Deny(now, code) }); err != nil {
		t.Fatal(err)
	}
	openTestWindow(t, st, now.Add(time.Minute))
	starter.err = nil
	if err := announcer.Reconcile(now.Add(time.Minute)); err != nil {
		t.Fatalf("new window: %v", err)
	}
	if starter.calls != 2 {
		t.Fatalf("attempts %d, want 2", starter.calls)
	}
}

func TestTheAnnouncementStopsWithTheDaemon(t *testing.T) {
	now := time.Now()
	starter := &fakeStarter{}
	announcer, st := announcerUnderTest(t, true, fakeZone, starter)
	openTestWindow(t, st, now)
	if err := announcer.Reconcile(now); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	stopped := announcer.run(ctx)
	cancel()
	<-stopped
	if starter.servers[0].shutdowns != 1 {
		t.Fatalf("shutdowns %d after the daemon stopped, want 1", starter.servers[0].shutdowns)
	}
	if err := announcer.Reconcile(now); !errors.Is(err, errAnnounceStopped) {
		t.Fatalf("after stop got %v, want errAnnounceStopped", err)
	}
	if starter.calls != 1 {
		t.Fatal("a stopped announcer opened again")
	}
}

func TestTheWildcardListenerAnnouncesNoLoopbackAddress(t *testing.T) {
	ips, err := announcedAddresses(net.IPv4zero)
	if errors.Is(err, errAnnounceNoAddress) {
		t.Skip("this machine has no address outside loopback and link-local to announce")
	}
	if err != nil {
		t.Fatalf("got %v", err)
	}
	for _, ip := range ips {
		if ip.IsLoopback() {
			t.Fatalf("announced the loopback address %v", ip)
		}
	}
}

func TestTheSpecificListenerAnnouncesItsOwnAddress(t *testing.T) {
	ips, err := announcedAddresses(net.ParseIP("192.0.2.40"))
	if err != nil || len(ips) != 1 || !ips[0].Equal(net.ParseIP("192.0.2.40")) {
		t.Fatalf("got %v, %v", ips, err)
	}
}

func TestTheWildcardAnnouncesNoLoopbackLinkLocalOrTailnetAddress(t *testing.T) {
	addrs := []net.Addr{
		&net.IPNet{IP: net.ParseIP("127.0.0.1"), Mask: net.CIDRMask(8, 32)},
		&net.IPNet{IP: net.ParseIP("::1"), Mask: net.CIDRMask(128, 128)},
		&net.IPNet{IP: net.ParseIP("169.254.10.1"), Mask: net.CIDRMask(16, 32)},
		&net.IPNet{IP: net.ParseIP("fe80::1"), Mask: net.CIDRMask(64, 128)},
		&net.IPNet{IP: net.ParseIP("100.64.0.1"), Mask: net.CIDRMask(10, 32)},
		&net.IPNet{IP: net.ParseIP("100.101.102.103"), Mask: net.CIDRMask(10, 32)},
		&net.IPNet{IP: net.ParseIP("100.127.255.254"), Mask: net.CIDRMask(10, 32)},
		&net.IPNet{IP: net.ParseIP("fd7a:115c:a1e0::1"), Mask: net.CIDRMask(64, 128)},
		&net.IPNet{IP: net.ParseIP("100.128.0.1"), Mask: net.CIDRMask(10, 32)},
		&net.IPNet{IP: net.ParseIP("192.0.2.50"), Mask: net.CIDRMask(24, 32)},
		&net.IPNet{IP: net.ParseIP("2001:db8::50"), Mask: net.CIDRMask(64, 128)},
		&net.IPAddr{IP: net.ParseIP("192.0.2.51")},
	}
	ips, err := announceableAddresses(addrs)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"100.128.0.1", "192.0.2.50", "2001:db8::50"}
	if len(ips) != len(want) {
		t.Fatalf("announced %v, want %v", ips, want)
	}
	for i, ip := range ips {
		if !ip.Equal(net.ParseIP(want[i])) {
			t.Fatalf("announced %v, want %v", ips, want)
		}
	}
}

func TestAWildcardWithOnlyTailnetAndLoopbackAnnouncesNothing(t *testing.T) {
	addrs := []net.Addr{
		&net.IPNet{IP: net.ParseIP("127.0.0.1"), Mask: net.CIDRMask(8, 32)},
		&net.IPNet{IP: net.ParseIP("100.100.1.1"), Mask: net.CIDRMask(10, 32)},
	}
	if _, err := announceableAddresses(addrs); !errors.Is(err, errAnnounceNoAddress) {
		t.Fatalf("got %v, want errAnnounceNoAddress", err)
	}
}

func TestTheConfiguredSettingDecidesWhetherTheDaemonAnnounces(t *testing.T) {
	off := false
	for _, tc := range []struct {
		name       string
		cfg        config.Config
		wantStarts int
		wantErr    error
	}{
		{name: "setting absent", cfg: config.Config{}, wantStarts: 1},
		{name: "setting off", cfg: config.Config{DeviceAnnounce: &off}, wantStarts: 0, wantErr: errAnnounceDisabled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig := newDeviceRig(t, time.Now)
			now := time.Now()
			openTestWindow(t, rig.st, now)
			starter := &fakeStarter{}
			announcer := newAnnouncer(rig.st, tc.cfg, []*deviceListener{rig.listener}, starter.start)
			err := announcer.Reconcile(now)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got %v, want %v", err, tc.wantErr)
			}
			if starter.calls != tc.wantStarts {
				t.Fatalf("started %d times, want %d", starter.calls, tc.wantStarts)
			}
		})
	}
}

func TestTheAnnouncementStopsWhenTheCertificateIsHandedOver(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	code, parsed := rig.openWindow("observer")
	now := time.Now()
	starter := &fakeStarter{}
	announcer := newDNSSDAnnouncer(rig.st, true, directAnnouncement(rig.listener), starter.start)
	if err := announcer.Reconcile(now); err != nil {
		t.Fatal(err)
	}
	csr := phoneRequest(t)
	if err := rig.st.UpdateDevices(now, func(registry *devices.Registry) error {
		return registry.Redeem(now, parsed, csr.Raw)
	}); err != nil {
		t.Fatalf("redeem: %v", err)
	}
	fingerprint := devices.ShortFingerprint(csr.RawSubjectPublicKeyInfo)
	if _, err := dispatchDevice(t, rig.reg, "device", "approve", code, "--fingerprint", fingerprint); err != nil {
		t.Fatalf("device approve: %v", err)
	}
	if err := rig.st.UpdateDevices(now, func(registry *devices.Registry) error {
		_, pairErr := registry.Pair(now, parsed, csr.Raw)
		return pairErr
	}); err != nil {
		t.Fatalf("collecting the certificate: %v", err)
	}
	if rig.st.DeviceRegistry().Pairing != nil {
		t.Fatal("the certificate was handed over but the window is still open")
	}
	if err := announcer.Reconcile(now); err != nil {
		t.Fatal(err)
	}
	if starter.servers[0].shutdowns != 1 {
		t.Fatalf("shutdowns %d after the certificate was handed over, want 1", starter.servers[0].shutdowns)
	}
}

func TestAWindowThatSurvivesARestartReopensTheAnnouncement(t *testing.T) {
	path := t.TempDir() + "/state.json"
	now := time.Now()
	before, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	openTestWindow(t, before, now)
	after, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	starter := &fakeStarter{}
	announcer := newDNSSDAnnouncer(after, true, fakeZone, starter.start)
	if err := announcer.Reconcile(now); err != nil {
		t.Fatalf("after restart: %v", err)
	}
	if starter.calls != 1 {
		t.Fatalf("started %d times after restart inside the window, want 1", starter.calls)
	}
}

func TestClosingTheAnnouncerTwiceShutsTheServerDownOnce(t *testing.T) {
	now := time.Now()
	starter := &fakeStarter{}
	announcer, st := announcerUnderTest(t, true, fakeZone, starter)
	openTestWindow(t, st, now)
	if err := announcer.Reconcile(now); err != nil {
		t.Fatal(err)
	}
	announcer.close()
	announcer.close()
	if starter.servers[0].shutdowns != 1 {
		t.Fatalf("shutdowns %d after two closes, want 1", starter.servers[0].shutdowns)
	}
}
