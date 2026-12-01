package host

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/discovery"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/hashicorp/mdns"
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
	_ = announcer.Reconcile(now)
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
	if err != nil {
		if !errors.Is(err, errAnnounceNoAddress) {
			t.Fatalf("got %v", err)
		}
		return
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
