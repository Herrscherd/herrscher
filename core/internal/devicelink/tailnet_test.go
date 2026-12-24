package devicelink

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/netip"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
	"github.com/Herrscherd/herrscher/core/internal/tailscale/tailscaletest"
	"github.com/Herrscherd/herrscher/core/localized"
)

func tailnetTestAddresses() tailnetAddresses {
	return tailnetAddresses{IPs: []netip.Addr{netip.MustParseAddr("127.0.0.1")}, DNSName: tailscaletest.DNSName}
}

func pairOverTailnet(t *testing.T, rig deviceRig) (Credentials, devices.DeviceID) {
	t.Helper()
	creds, _ := rig.pairAndApprove()
	return creds, rig.deviceID()
}

func TestTheDaemonRefusesToStartWithoutTailscaled(t *testing.T) {
	fixture := newDeviceFixture(t, time.Now)
	absent := tailscale.Client{Socket: filepath.Join(t.TempDir(), "absent.sock")}
	_, err := fixture.open(t.Context(), Settings{TailnetPort: 8443}, absent)
	if !errors.Is(err, tailscale.ErrUnavailable) {
		t.Fatalf("got %v, want ErrUnavailable", err)
	}
}

func TestAStuckTailscaledRefusesTheStartWithinTheLookupDeadline(t *testing.T) {
	socket := tailscaletest.SocketPath(t)
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(listener)
	go holdConnectionsSilently(listener)
	started := time.Now()
	_, err = resolveWithin(t.Context(), clitext.NewMessages(), Settings{TailnetPort: 8443}, tailscale.Client{Socket: socket}, 50*time.Millisecond)
	if !errors.Is(err, tailscale.ErrTimeout) || errors.Is(err, tailscale.ErrUnavailable) {
		t.Fatalf("lookup on a silent tailscaled = %v, want ErrTimeout and not ErrUnavailable", err)
	}
	if wrapped, ok := errors.AsType[*localized.Error](err); !ok || string(wrapped.Key()) != string(clitext.ServeDeviceTailscale) {
		t.Fatalf("lookup on a silent tailscaled = %v, want the serve.device_tailscale remedy", err)
	}
	if waited := time.Since(started); waited > 5*time.Second {
		t.Fatalf("lookup on a silent tailscaled took %v, want the deadline to cut it", waited)
	}
	if stuck, ok := errors.AsType[*tailscale.TimeoutError](err); !ok || stuck.After != 50*time.Millisecond {
		t.Fatalf("lookup on a silent tailscaled = %v, want the deadline that cut it", err)
	}
}

func TestTheStartupLookupAsksTailscaledForItsOwnNodeOnly(t *testing.T) {
	fake := tailscaletest.NewDaemon()
	if _, err := readTailnetAddresses(t.Context(), fake.Client(t)); err != nil {
		t.Fatal(err)
	}
	if query := fake.AskedStatusQuery(); query != tailscale.SelfQuery {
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
	fake := tailscaletest.NewDaemon()
	fake.SetStatus(`{"Self":{"DNSName":"herrscher.tailnet.test.","TailscaleIPs":[]}}`)
	fixture := newDeviceFixture(t, time.Now)
	_, err := fixture.open(t.Context(), Settings{TailnetPort: 8443}, fake.Client(t))
	if !errors.Is(err, tailscale.ErrNoAddress) {
		t.Fatalf("got %v, want ErrNoAddress", err)
	}
}

func TestTheCertificateNamesTheTailnetAddresses(t *testing.T) {
	fake := tailscaletest.NewDaemon()
	rig := newTailnetRig(t, fake.Client(t))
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
	for _, host := range []string{"127.0.0.1", tailscaletest.DNSName} {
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
	fake := tailscaletest.NewDaemon()
	rig := newTailnetRig(t, fake.Client(t))
	_, deviceID := pairOverTailnet(t, rig)
	registry := rig.st.DeviceRegistry()
	device, found := registry.Find(deviceID)
	if !found || device.Tailnet == nil {
		t.Fatal("a device paired over the tailnet must keep the node it paired from")
	}
	if device.Tailnet.StableID != tailscaletest.PeerID || device.Tailnet.Login != tailscaletest.PeerLogin {
		t.Fatalf("tailnet = %+v, want node nNodeA and its login", *device.Tailnet)
	}
}

func TestADeviceConnectsOverTheTailnetFromItsNode(t *testing.T) {
	fake := tailscaletest.NewDaemon()
	rig := newTailnetRig(t, fake.Client(t))
	creds, _ := pairOverTailnet(t, rig)
	if err := commandOver(t, creds, rig.addr); err != nil {
		t.Fatal(err)
	}
}

func TestAConnectionFromAnotherNodeIsRefusedWithAValidCertificate(t *testing.T) {
	fake := tailscaletest.NewDaemon()
	rig := newTailnetRig(t, fake.Client(t))
	creds, _ := pairOverTailnet(t, rig)
	before := deviceLastSeen(t, rig)
	fake.SetStableID("nNodeB")
	_, err := Dial(t.Context(), rig.addr, creds, ChannelCommand)
	if !errors.Is(err, devices.ErrTailnetNodeMismatch) {
		t.Fatalf("got %v, want ErrTailnetNodeMismatch", err)
	}
	if after := deviceLastSeen(t, rig); !after.Equal(before) {
		t.Fatal("a refused node must not refresh the device's last connection")
	}
}

func TestAnUnknownPeerIsClosedBeforeAnyRead(t *testing.T) {
	fake := tailscaletest.NewDaemon()
	rig := newTailnetRig(t, fake.Client(t))
	fake.AnswerWhois(tailscaletest.WhoisUnknown)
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
	fake := tailscaletest.NewDaemon()
	rig := newTailnetRig(t, fake.Client(t))
	code := rig.openWindow()
	fake.AnswerWhois(tailscaletest.WhoisUnknown)
	if _, err := Pair(t.Context(), rig.addr, code, rig.pin(), newDeviceKey(t)); err == nil {
		t.Fatalf("an unknown peer must not pair, pairing code %s", code.String())
	}
	if pending := rig.st.DeviceRegistry().Pairing; pending == nil || pending.Pending != nil {
		t.Fatal("an unknown peer must not redeem the pairing code")
	}
}

func TestAWhoisErrorRefusesTheConnection(t *testing.T) {
	fake := tailscaletest.NewDaemon()
	route := &tailnetRoute{client: fake.Client(t)}
	fake.AnswerWhois(tailscaletest.WhoisBroken)
	if _, err := route.identify(t.Context(), &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 40000}); err == nil {
		t.Fatal("a whois that fails must refuse the connection")
	}
}

func TestAWhoisThatTimesOutRefusesTheConnection(t *testing.T) {
	fake := tailscaletest.NewDaemon()
	route := &tailnetRoute{client: fake.Client(t)}
	fake.AnswerWhois(tailscaletest.WhoisSilent)
	started := time.Now()
	if _, err := route.identify(t.Context(), &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 40000}); err == nil {
		t.Fatal("a whois that never answers must refuse the connection")
	}
	if elapsed := time.Since(started); elapsed > tailnetWhoisTimeout+deviceTestTimeout {
		t.Fatalf("the whois deadline took %s, want at most %s", elapsed, tailnetWhoisTimeout)
	}
}

func TestAnUnmappedIPv4PeerIsAskedAsIPv4(t *testing.T) {
	fake := tailscaletest.NewDaemon()
	route := &tailnetRoute{client: fake.Client(t)}
	mapped := &net.TCPAddr{IP: net.ParseIP("::ffff:127.0.0.1"), Port: 40000}
	node, err := route.identify(t.Context(), mapped)
	if err != nil || node.StableID != tailscaletest.PeerID {
		t.Fatalf("got %+v, %v; want node nNodeA for an IPv4 peer", node, err)
	}
	if asked := fake.AskedAddress(); asked != "127.0.0.1:40000" {
		t.Fatalf("tailscaled was asked about %q, want the IPv4 form", asked)
	}
}

func TestAShutdownStopsBothRoutesWithoutLeakingTheListeners(t *testing.T) {
	doors := newDeviceFixture(t, time.Now).openBothRoutes(tailscaletest.NewDaemon().Client(t))
	if len(doors.doors) != 2 {
		t.Fatalf("got %d routes, want the local and the tailnet route", len(doors.doors))
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	released := doors.Serve(ctx, echoChannels{})
	cancel()
	select {
	case <-released:
	case <-time.After(deviceTestTimeout):
		t.Fatal("the device listeners did not stop with the hub")
	}
	for _, opened := range doors.doors {
		if _, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", opened.socket.Addr().String()); err == nil {
			t.Fatalf("the %s route must stop accepting connections", opened.kind)
		}
	}
}

func serveBothRoutes(t *testing.T, client tailscale.Client) (deviceRig, deviceRig) {
	t.Helper()
	fixture := newDeviceFixture(t, time.Now)
	doors := fixture.openBothRoutes(client)
	local := fixture.serve(doors.server.listen(doors.doors[0], doors.routes, echoChannels{}))
	tailnet := fixture.serve(doors.server.listen(doors.doors[1], doors.routes, echoChannels{}))
	return local, tailnet
}

func TestTheLocalRouteStillAdmitsADeviceThatPairedOutsideTheTailnet(t *testing.T) {
	fake := tailscaletest.NewDaemon()
	local, tailnet := serveBothRoutes(t, fake.Client(t))
	creds, _ := local.pairAndApprove()
	if _, err := Dial(t.Context(), tailnet.addr, creds, ChannelCommand); !errors.Is(err, devices.ErrOutsideTailnet) {
		t.Fatalf("the tailnet route must refuse a device paired outside it, got %v", err)
	}
	if err := commandOver(t, creds, local.addr); err != nil {
		t.Fatal(err)
	}
}

func TestTheLocalRouteAdmitsADeviceThatPairedOverTheTailnetOnItsCertificateAlone(t *testing.T) {
	fake := tailscaletest.NewDaemon()
	local, tailnet := serveBothRoutes(t, fake.Client(t))
	creds, _ := tailnet.pairAndApprove()
	fake.SetStableID("nNodeB")
	if err := commandOver(t, creds, local.addr); err != nil {
		t.Fatal(err)
	}
	if _, err := Dial(t.Context(), tailnet.addr, creds, ChannelCommand); !errors.Is(err, devices.ErrTailnetNodeMismatch) {
		t.Fatalf("the tailnet route must still pin the node, got %v", err)
	}
}

func TestAnOpenTailnetConnectionKeepsAnsweringWhileItsNodeStaysOnTheTailnet(t *testing.T) {
	fake := tailscaletest.NewDaemon()
	rig := newTailnetRigAt(t, fake.Client(t), 5*time.Millisecond, time.Now)
	creds, _ := pairOverTailnet(t, rig)
	conn, err := Dial(t.Context(), rig.addr, creds, ChannelCommand)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(conn)
	waitForDevice(t, func() bool { return fake.WhoisCalls() >= 3 })
	if err := askOver(conn); err != nil {
		t.Fatal(err)
	}
}

func TestAnOpenTailnetConnectionIsClosedWhenItsNodeLeavesTheTailnet(t *testing.T) {
	fake := tailscaletest.NewDaemon()
	rig := newTailnetRigAt(t, fake.Client(t), 5*time.Millisecond, time.Now)
	creds, _ := pairOverTailnet(t, rig)
	conn, err := Dial(t.Context(), rig.addr, creds, ChannelCommand)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(conn)
	fake.AnswerWhois(tailscaletest.WhoisUnknown)
	requireServerClosed(t, conn)
}

func TestAnOpenTailnetConnectionIsClosedWhenItsNodeIsReplaced(t *testing.T) {
	fake := tailscaletest.NewDaemon()
	rig := newTailnetRigAt(t, fake.Client(t), 5*time.Millisecond, time.Now)
	creds, _ := pairOverTailnet(t, rig)
	conn, err := Dial(t.Context(), rig.addr, creds, ChannelCommand)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(conn)
	fake.SetStableID("nNodeB")
	requireServerClosed(t, conn)
}

func TestAWhoisFailureClosesAnOpenTailnetConnection(t *testing.T) {
	fake := tailscaletest.NewDaemon()
	rig := newTailnetRigAt(t, fake.Client(t), 5*time.Millisecond, time.Now)
	creds, _ := pairOverTailnet(t, rig)
	conn, err := Dial(t.Context(), rig.addr, creds, ChannelCommand)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(conn)
	fake.AnswerWhois(tailscaletest.WhoisBroken)
	requireServerClosed(t, conn)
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

func TestARenewalOverTheTailnetFromThePinnedNodeSucceeds(t *testing.T) {
	fake := tailscaletest.NewDaemon()
	clock := newStepClock(time.Now().Add(-25 * renewalTestDay))
	rig := newTailnetRigAt(t, fake.Client(t), 0, clock.Now)
	creds, _ := rig.pairAndApprove()
	renewalNow(clock)

	renewed, err := Renew(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t))
	if err != nil {
		t.Fatalf("renew over the tailnet from the pinned node: %v", err)
	}
	if err := commandOver(t, renewed, rig.addr); err != nil {
		t.Fatal(err)
	}
}

func TestARenewalFromAnotherTailnetNodeIsRefusedAndChangesNothing(t *testing.T) {
	fake := tailscaletest.NewDaemon()
	clock := newStepClock(time.Now().Add(-25 * renewalTestDay))
	rig := newTailnetRigAt(t, fake.Client(t), 0, clock.Now)
	creds, _ := rig.pairAndApprove()
	renewalNow(clock)
	before := deviceRecord(t, rig)
	fake.SetStableID("nNodeC")

	if _, err := Renew(t.Context(), rig.addr, rig.pin(), creds, newDeviceKey(t)); !errors.Is(err, devices.ErrTailnetNodeMismatch) {
		t.Fatalf("renew from another node = %v, want ErrTailnetNodeMismatch", err)
	}
	if after := deviceRecord(t, rig); after.Serial != before.Serial {
		t.Fatal("a renewal refused on the tailnet must keep the certificate the record holds")
	}
}
