package host

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/devicelink"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
	"github.com/Herrscherd/herrscher/core/localized"
)

const testTailnetName = "herrscher.tailnet.test"

type fakeTailscaled struct {
	mu       sync.Mutex
	status   string
	stableID string
	unknown  bool
	broken   bool
	hang     bool
	whois    int
	lastAddr string
	statusQ  string
}

func newFakeTailscaled() *fakeTailscaled {
	return &fakeTailscaled{
		status:   fmt.Sprintf(`{"Self":{"StableID":"nSelf","DNSName":"%s.","TailscaleIPs":["127.0.0.1"],"Online":true}}`, testTailnetName),
		stableID: "nNodeA",
	}
}

func (f *fakeTailscaled) setStableID(stableID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stableID = stableID
}

func (f *fakeTailscaled) setWhois(unknown, broken, hang bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unknown, f.broken, f.hang = unknown, broken, hang
}

func (f *fakeTailscaled) setStatus(body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status = body
}

func (f *fakeTailscaled) whoisCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.whois
}

func (f *fakeTailscaled) askedAddress() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastAddr
}

func (f *fakeTailscaled) askedStatusQuery() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.statusQ
}

func (f *fakeTailscaled) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	status, stableID, unknown, broken, hang := f.status, f.stableID, f.unknown, f.broken, f.hang
	if r.URL.Path == tailscale.StatusPath {
		f.statusQ = r.URL.RawQuery
	}
	if r.URL.Path == "/localapi/v0/whois" {
		f.whois++
		f.lastAddr = r.URL.Query().Get("addr")
	}
	f.mu.Unlock()
	switch {
	case r.URL.Path == tailscale.StatusPath:
		obs.LogWriteFailure(io.WriteString(w, status))
	case hang:
		<-r.Context().Done()
	case unknown:
		http.Error(w, "peer not found", http.StatusNotFound)
	case broken:
		http.Error(w, "boom", http.StatusInternalServerError)
	case r.URL.Path == "/localapi/v0/whois":
		obs.LogWriteFailure(fmt.Fprintf(w, `{"Node":{"StableID":%q},"UserProfile":{"LoginName":"shan@example.test"}}`, stableID))
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeTailscaled) client(t *testing.T) tailscale.Client {
	t.Helper()
	socket := testSocketPath(t, "ts.sock")
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: f, ReadHeaderTimeout: time.Second}
	go func() { obs.LogCleanup(server.Serve(listener)) }()
	t.Cleanup(func() { obs.LogCleanup(server.Close()) })
	return tailscale.Client{Socket: socket}
}

func tailnetTestAddresses() tailnetAddresses {
	return tailnetAddresses{IPs: []netip.Addr{netip.MustParseAddr("127.0.0.1")}, DNSName: testTailnetName}
}

func newTailnetRig(t *testing.T, client tailscale.Client) deviceRig {
	t.Helper()
	return newTailnetRigEvery(t, client, 0)
}

func newTailnetRigEvery(t *testing.T, client tailscale.Client, every time.Duration) deviceRig {
	t.Helper()
	return newTailnetRigAt(t, client, every, time.Now)
}

func newTailnetRigAt(t *testing.T, client tailscale.Client, every time.Duration, clock func() time.Time) deviceRig {
	t.Helper()
	fixture := newDeviceFixtureAt(t, clock)
	ctx, cancel := context.WithCancel(t.Context())
	server, err := loadDeviceServer(ctx, clitext.NewMessages(), fixture.st, clock, tailnetTestAddresses().hosts())
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	route, err := listenTailnet(ctx, clitext.NewMessages(), server, tailnetTestAddresses(), 0, client)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	route.tailnet.recheckEvery = every
	released := serveDevices(ctx, route, fixture.hub)
	t.Cleanup(func() {
		cancel()
		<-released
	})
	return fixture.rig(route.listener.Addr().String(), route)
}

func pairOverTailnet(t *testing.T, rig deviceRig) (devicelink.Credentials, devices.DeviceID) {
	t.Helper()
	creds, _ := rig.pairAndApprove("viewer")
	return creds, rig.deviceID()
}

func TestTheTailnetRouteIsOffByDefault(t *testing.T) {
	var cfg config.Config
	fixture := newDeviceFixture(t)
	listeners, err := listenForDevices(t.Context(), clitext.NewMessages(), cfg, fixture.st, tailscale.Client{Socket: testSocketPath(t, "absent.sock")})
	if err != nil || len(listeners) != 0 {
		t.Fatalf("got %d listeners, %v; want none and no look at tailscaled", len(listeners), err)
	}
}

func TestTheDaemonRefusesToStartWithoutTailscaled(t *testing.T) {
	fixture := newDeviceFixture(t)
	cfg := config.Config{DeviceTailscale: config.DeviceTailscale{Port: 8443}}
	absent := tailscale.Client{Socket: testSocketPath(t, "absent.sock")}
	_, err := listenForDevices(t.Context(), clitext.NewMessages(), cfg, fixture.st, absent)
	if !errors.Is(err, tailscale.ErrUnavailable) {
		t.Fatalf("got %v, want ErrUnavailable", err)
	}
}

func TestAStuckTailscaledRefusesTheStartWithinTheLookupDeadline(t *testing.T) {
	socket := testSocketPath(t, "ts.sock")
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(listener)
	go holdConnectionsSilently(listener)
	cfg := config.Config{DeviceTailscale: config.DeviceTailscale{Port: 8443}}
	started := time.Now()
	_, err = resolveDeviceRoutes(t.Context(), clitext.NewMessages(), cfg, tailscale.Client{Socket: socket}, 50*time.Millisecond)
	if !errors.Is(err, tailscale.ErrTimeout) || errors.Is(err, tailscale.ErrUnavailable) {
		t.Fatalf("lookup on a silent tailscaled = %v, want ErrTimeout and not ErrUnavailable", err)
	}
	if wrapped, ok := errors.AsType[*localized.Error](err); !ok || string(wrapped.Key()) != string(clitext.ServeDeviceTailscale) {
		t.Fatalf("lookup on a silent tailscaled = %v, want the serve.device_tailscale remedy", err)
	}
	if waited := time.Since(started); waited > 5*time.Second {
		t.Fatalf("lookup on a silent tailscaled took %v, want the deadline to cut it", waited)
	}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		text := LocalizeError(clitext.NewMessages(), lang, err).Error()
		if !strings.Contains(text, "tailscale status") || !strings.Contains(text, "deviceTailscale") {
			t.Errorf("%s text for a silent tailscaled = %q, want the timeout remedy", lang, text)
		}
		if deadline := clitext.FormatDuration(lang, 50*time.Millisecond); !strings.Contains(text, deadline) {
			t.Errorf("%s text for a silent tailscaled = %q, want the lookup deadline %q", lang, text, deadline)
		}
	}
}

func TestTheStartupTimeoutTextNamesTheStartupDeadline(t *testing.T) {
	err := clitext.NewMessages().CausedFailure(i18n.English, &tailscale.TimeoutError{After: tailnetStartupTimeout, Err: tailscale.ErrTimeout}, clitext.ServeDeviceTailscale, nil)
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		text := LocalizeError(clitext.NewMessages(), lang, err).Error()
		if deadline := clitext.FormatDuration(lang, tailnetStartupTimeout); !strings.Contains(text, deadline) {
			t.Errorf("%s startup timeout text = %q, want the startup deadline %q", lang, text, deadline)
		}
	}
}

func TestTheStartupLookupAsksTailscaledForItsOwnNodeOnly(t *testing.T) {
	fake := newFakeTailscaled()
	if _, err := readTailnetAddresses(t.Context(), fake.client(t)); err != nil {
		t.Fatal(err)
	}
	if query := fake.askedStatusQuery(); query != tailscale.SelfQuery {
		t.Fatalf("status query at startup = %q, want %q", query, tailscale.SelfQuery)
	}
}

func holdConnectionsSilently(listener net.Listener) {
	var held []net.Conn
	defer func() {
		for _, conn := range held {
			obs.CloseRead(conn)
		}
	}()
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		held = append(held, conn)
	}
}

func TestTheDaemonRefusesToStartWithoutATailnetAddress(t *testing.T) {
	fake := newFakeTailscaled()
	fake.setStatus(`{"Self":{"DNSName":"herrscher.tailnet.test.","TailscaleIPs":[]}}`)
	fixture := newDeviceFixture(t)
	cfg := config.Config{DeviceTailscale: config.DeviceTailscale{Port: 8443}}
	_, err := listenForDevices(t.Context(), clitext.NewMessages(), cfg, fixture.st, fake.client(t))
	if !errors.Is(err, tailscale.ErrNoAddress) {
		t.Fatalf("got %v, want ErrNoAddress", err)
	}
}

func TestTheCertificateNamesTheTailnetAddresses(t *testing.T) {
	fake := newFakeTailscaled()
	rig := newTailnetRig(t, fake.client(t))
	raw, err := (&tls.Dialer{Config: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS13}}).DialContext(t.Context(), "tcp", rig.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(raw)
	conn, isTLS := raw.(*tls.Conn)
	if !isTLS {
		t.Fatal("the tailnet route must speak TLS")
	}
	presented := conn.ConnectionState().PeerCertificates
	if len(presented) == 0 {
		t.Fatal("the route must present a server certificate")
	}
	for _, host := range []string{"127.0.0.1", testTailnetName} {
		if presented[0].VerifyHostname(host) != nil {
			t.Fatalf("the server certificate must name %s", host)
		}
	}
}

func deviceLastSeen(t *testing.T, rig deviceRig) time.Time {
	t.Helper()
	registry := rig.st.DeviceRegistry()
	device, found := registry.Find(rig.deviceID())
	if !found {
		t.Fatal("the paired device must be in the registry")
	}
	return device.LastSeen
}

func TestAPairingOverTheTailnetKeepsTheNodeAndItsLogin(t *testing.T) {
	fake := newFakeTailscaled()
	rig := newTailnetRig(t, fake.client(t))
	_, deviceID := pairOverTailnet(t, rig)
	registry := rig.st.DeviceRegistry()
	device, found := registry.Find(deviceID)
	if !found || device.Tailnet == nil {
		t.Fatal("a device paired over the tailnet must keep the node it paired from")
	}
	if device.Tailnet.StableID != "nNodeA" || device.Tailnet.Login != "shan@example.test" {
		t.Fatalf("tailnet = %+v, want node nNodeA and its login", *device.Tailnet)
	}
}

func TestADeviceConnectsOverTheTailnetFromItsNode(t *testing.T) {
	fake := newFakeTailscaled()
	rig := newTailnetRig(t, fake.client(t))
	creds, _ := pairOverTailnet(t, rig)
	requireNoSchedules(t, deviceCommand(t, creds, rig.addr, "schedule", "list"))
}

func TestAConnectionFromAnotherNodeIsRefusedWithAValidCertificate(t *testing.T) {
	fake := newFakeTailscaled()
	rig := newTailnetRig(t, fake.client(t))
	creds, _ := pairOverTailnet(t, rig)
	before := deviceLastSeen(t, rig)
	fake.setStableID("nNodeB")
	_, err := devicelink.Dial(t.Context(), rig.addr, creds, devicelink.ChannelCommand)
	if !errors.Is(err, devices.ErrTailnetNodeMismatch) {
		t.Fatalf("got %v, want ErrTailnetNodeMismatch", err)
	}
	if after := deviceLastSeen(t, rig); !after.Equal(before) {
		t.Fatal("a refused node must not refresh the device's last connection")
	}
}

func TestAnUnknownPeerIsClosedBeforeAnyRead(t *testing.T) {
	fake := newFakeTailscaled()
	rig := newTailnetRig(t, fake.client(t))
	fake.setWhois(true, false, false)
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", rig.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(conn)
	if _, writeErr := conn.Write([]byte(`{"channel":"command"}` + "\n")); writeErr != nil {
		t.Fatal(writeErr)
	}
	if deadlineErr := conn.SetReadDeadline(time.Now().Add(deviceTestTimeout)); deadlineErr != nil {
		t.Fatal(deadlineErr)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if len(line) != 0 || err == nil {
		t.Fatalf("got %q, %v; want the connection closed without a reply", line, err)
	}
}

func TestAnUnknownPeerCannotPair(t *testing.T) {
	fake := newFakeTailscaled()
	rig := newTailnetRig(t, fake.client(t))
	code, parsed := rig.openWindow("viewer")
	fake.setWhois(true, false, false)
	if _, err := devicelink.Pair(t.Context(), rig.addr, parsed, rig.pin(), newDeviceKey(t)); err == nil {
		t.Fatalf("an unknown peer must not pair, pairing code %s", code)
	}
	if pending := rig.st.DeviceRegistry().Pairing; pending == nil || pending.Pending != nil {
		t.Fatal("an unknown peer must not redeem the pairing code")
	}
}

func TestAWhoisErrorRefusesTheConnection(t *testing.T) {
	fake := newFakeTailscaled()
	route := &tailnetRoute{client: fake.client(t)}
	fake.setWhois(false, true, false)
	if _, err := route.identify(t.Context(), &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 40000}); err == nil {
		t.Fatal("a whois that fails must refuse the connection")
	}
}

func TestAWhoisThatTimesOutRefusesTheConnection(t *testing.T) {
	fake := newFakeTailscaled()
	route := &tailnetRoute{client: fake.client(t)}
	fake.setWhois(false, false, true)
	started := time.Now()
	if _, err := route.identify(t.Context(), &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 40000}); err == nil {
		t.Fatal("a whois that never answers must refuse the connection")
	}
	if elapsed := time.Since(started); elapsed > tailnetWhoisTimeout+deviceTestTimeout {
		t.Fatalf("the whois deadline took %s, want at most %s", elapsed, tailnetWhoisTimeout)
	}
}

func TestAnUnmappedIPv4PeerIsAskedAsIPv4(t *testing.T) {
	fake := newFakeTailscaled()
	route := &tailnetRoute{client: fake.client(t)}
	mapped := &net.TCPAddr{IP: net.ParseIP("::ffff:127.0.0.1"), Port: 40000}
	node, err := route.identify(t.Context(), mapped)
	if err != nil || node.StableID != "nNodeA" {
		t.Fatalf("got %+v, %v; want node nNodeA for an IPv4 peer", node, err)
	}
	if asked := fake.askedAddress(); asked != "127.0.0.1:40000" {
		t.Fatalf("tailscaled was asked about %q, want the IPv4 form", asked)
	}
}

func TestTheDeviceListShowsThePairingRoute(t *testing.T) {
	fake := newFakeTailscaled()
	rig := newTailnetRig(t, fake.client(t))
	pairOverTailnet(t, rig)
	out, err := dispatchDevice(t, rig.reg, "device", "list")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "route: tailnet (node nNodeA, login shan@example.test)") {
		t.Fatalf("device list must show the tailnet route:\n%s", out)
	}
}

func TestAShutdownStopsBothRoutesWithoutLeakingTheListeners(t *testing.T) {
	fake := newFakeTailscaled()
	fixture := newDeviceFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	listeners, port := listenOnAFreeTailnetPort(ctx, t, fixture.st, fake.client(t))
	if len(listeners) != 2 {
		t.Fatalf("got %d listeners, want the local and the tailnet route", len(listeners))
	}
	released := serveDeviceListeners(ctx, listeners, fixture.hub)
	cancel()
	select {
	case <-released:
	case <-time.After(deviceTestTimeout):
		t.Fatal("the device listeners did not stop with the hub")
	}
	if _, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port))); err == nil {
		t.Fatal("the tailnet route must stop accepting connections")
	}
}

func TestTheLocalRouteStillAdmitsADeviceThatPairedOutsideTheTailnet(t *testing.T) {
	fake := newFakeTailscaled()
	fixture := newDeviceFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	listeners, _ := listenOnAFreeTailnetPort(ctx, t, fixture.st, fake.client(t))
	released := serveDeviceListeners(ctx, listeners, fixture.hub)
	t.Cleanup(func() {
		cancel()
		<-released
	})
	local := fixture.rig(listeners[0].listener.Addr().String(), listeners[0])
	tailnet := fixture.rig(listeners[1].listener.Addr().String(), listeners[1])
	creds, _ := local.pairAndApprove("viewer")
	if _, err := devicelink.Dial(t.Context(), tailnet.addr, creds, devicelink.ChannelCommand); !errors.Is(err, devices.ErrOutsideTailnet) {
		t.Fatalf("the tailnet route must refuse a device paired outside it, got %v", err)
	}
	requireNoSchedules(t, deviceCommand(t, creds, local.addr, "schedule", "list"))
}

func TestTheLocalRouteAdmitsADeviceThatPairedOverTheTailnetOnItsCertificateAlone(t *testing.T) {
	fake := newFakeTailscaled()
	fixture := newDeviceFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	listeners, _ := listenOnAFreeTailnetPort(ctx, t, fixture.st, fake.client(t))
	released := serveDeviceListeners(ctx, listeners, fixture.hub)
	t.Cleanup(func() {
		cancel()
		<-released
	})
	local := fixture.rig(listeners[0].listener.Addr().String(), listeners[0])
	tailnet := fixture.rig(listeners[1].listener.Addr().String(), listeners[1])
	creds, _ := tailnet.pairAndApprove("viewer")
	fake.setStableID("nNodeB")
	requireNoSchedules(t, deviceCommand(t, creds, local.addr, "schedule", "list"))
	if _, err := devicelink.Dial(t.Context(), tailnet.addr, creds, devicelink.ChannelCommand); !errors.Is(err, devices.ErrTailnetNodeMismatch) {
		t.Fatalf("the tailnet route must still pin the node, got %v", err)
	}
}

func TestAnOpenTailnetConnectionKeepsAnsweringWhileItsNodeStaysOnTheTailnet(t *testing.T) {
	fake := newFakeTailscaled()
	rig := newTailnetRigEvery(t, fake.client(t), 5*time.Millisecond)
	creds, _ := pairOverTailnet(t, rig)
	conn, err := devicelink.Dial(t.Context(), rig.addr, creds, devicelink.ChannelCommand)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(conn)
	waitForDevice(t, func() bool { return fake.whoisCalls() >= 3 })
	requireNoSchedules(t, writeCommand(t, conn, "schedule", "list"))
}

func TestAnOpenTailnetConnectionIsClosedWhenItsNodeLeavesTheTailnet(t *testing.T) {
	fake := newFakeTailscaled()
	rig := newTailnetRigEvery(t, fake.client(t), 5*time.Millisecond)
	creds, _ := pairOverTailnet(t, rig)
	conn, err := devicelink.Dial(t.Context(), rig.addr, creds, devicelink.ChannelCommand)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(conn)
	fake.setWhois(true, false, false)
	requireServerClosed(t, conn)
}

func TestAnOpenTailnetConnectionIsClosedWhenItsNodeIsReplaced(t *testing.T) {
	fake := newFakeTailscaled()
	rig := newTailnetRigEvery(t, fake.client(t), 5*time.Millisecond)
	creds, _ := pairOverTailnet(t, rig)
	conn, err := devicelink.Dial(t.Context(), rig.addr, creds, devicelink.ChannelCommand)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(conn)
	fake.setStableID("nNodeB")
	requireServerClosed(t, conn)
}

func TestAWhoisFailureClosesAnOpenTailnetConnection(t *testing.T) {
	fake := newFakeTailscaled()
	rig := newTailnetRigEvery(t, fake.client(t), 5*time.Millisecond)
	creds, _ := pairOverTailnet(t, rig)
	conn, err := devicelink.Dial(t.Context(), rig.addr, creds, devicelink.ChannelCommand)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(conn)
	fake.setWhois(false, true, false)
	requireServerClosed(t, conn)
}

func requireNoSchedules(t *testing.T, resp cmdResponse) {
	t.Helper()
	want := clitext.NewMessages().For(i18n.English).Text(clitext.HostScheduleNone, nil)
	if resp.Err != nil || resp.Ok == nil || *resp.Ok != want {
		t.Fatalf("got %+v, want the output %q of an empty schedule list", resp, want)
	}
}

func requireServerClosed(t *testing.T, conn net.Conn) {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(deviceTestTimeout)); err != nil {
		t.Fatal(err)
	}
	_, err := bufio.NewReader(conn).ReadBytes('\n')
	var timedOut net.Error
	if err == nil || (errors.As(err, &timedOut) && timedOut.Timeout()) {
		t.Fatalf("the server must close the connection, read error: %v", err)
	}
}

func listenOnAFreeTailnetPort(ctx context.Context, t *testing.T, store *state.State, client tailscale.Client) ([]*deviceListener, int) {
	t.Helper()
	const attempts = 5
	for range attempts {
		port := freeLocalPort(ctx, t)
		cfg := config.Config{DeviceListen: "127.0.0.1:0", DeviceTailscale: config.DeviceTailscale{Port: port}}
		listeners, err := listenForDevices(ctx, clitext.NewMessages(), cfg, store, client)
		if err == nil {
			return listeners, port
		}
		if !errors.Is(err, syscall.EADDRINUSE) {
			t.Fatal(err)
		}
	}
	t.Fatalf("no free tailnet port after %d attempts", attempts)
	return nil, 0
}

func freeLocalPort(ctx context.Context, t *testing.T) int {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address, isTCP := listener.Addr().(*net.TCPAddr)
	if !isTCP {
		t.Fatal("a TCP listener must have a TCP address")
	}
	obs.LogCleanup(listener.Close())
	return address.Port
}

func TestARenewalOverTheTailnetFromThePinnedNodeSucceeds(t *testing.T) {
	fake := newFakeTailscaled()
	clock := newStepClock(time.Now().Add(-25 * renewalTestDay))
	rig := newTailnetRigAt(t, fake.client(t), 0, clock.Now)
	creds, _ := rig.pairAndApprove("viewer")
	renewalNow(clock)

	renewed, err := devicelink.Renew(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t))
	if err != nil {
		t.Fatalf("renew over the tailnet from the pinned node: %v", err)
	}
	requireNoSchedules(t, deviceCommand(t, renewed, rig.addr, "schedule", "list"))
}

func TestARenewalFromAnotherTailnetNodeIsRefusedAndChangesNothing(t *testing.T) {
	fake := newFakeTailscaled()
	clock := newStepClock(time.Now().Add(-25 * renewalTestDay))
	rig := newTailnetRigAt(t, fake.client(t), 0, clock.Now)
	creds, _ := rig.pairAndApprove("viewer")
	renewalNow(clock)
	before := deviceRecord(t, rig)
	fake.setStableID("nNodeC")

	if _, err := devicelink.Renew(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t)); !errors.Is(err, devices.ErrTailnetNodeMismatch) {
		t.Fatalf("renew from another node = %v, want ErrTailnetNodeMismatch", err)
	}
	if after := deviceRecord(t, rig); after.Serial != before.Serial {
		t.Fatal("a renewal refused on the tailnet must keep the certificate the record holds")
	}
}

func listenForDevices(ctx context.Context, messages *clitext.Messages, cfg config.Config, store *state.State, client tailscale.Client) ([]*deviceListener, error) {
	routes, err := resolveDeviceRoutes(ctx, messages, cfg, client, tailnetStartupTimeout)
	if err != nil {
		return nil, err
	}
	return listenOnDeviceRoutes(ctx, messages, cfg, store, routes, client)
}
