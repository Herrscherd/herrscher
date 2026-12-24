package host

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/devicelink"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const deviceSecretValue = "s3cret"

func TestDevicePairShowsTheDaemonFingerprintThatPinsIt(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	out, err := dispatchDevice(t, rig.reg, "device", "pair", "--role", "viewer")
	if err != nil {
		t.Fatalf("device pair: %v", err)
	}
	if !strings.Contains(out, rig.pin().String()) {
		t.Fatalf("device pair did not show the daemon fingerprint %q:\n%s", rig.pin(), out)
	}
}

func TestPairingRefusesADaemonWhoseAuthorityIsNotPinned(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	_, parsed := rig.openWindow("viewer")
	impostor := listenerCertificate(t, t.TempDir(), "127.0.0.1")
	received := make(chan int64, 1)
	addr := fakeDaemon(t, impostor, func(conn *tls.Conn) {
		n, copyErr := io.Copy(io.Discard, conn)
		received <- n
		obs.LogCleanup(copyErr)
	})
	_, err := devicelink.Pair(rig.t.Context(), addr, parsed, rig.pin(), newDeviceKey(t))
	if !errors.Is(err, devices.ErrAuthorityPinMismatch) {
		t.Fatalf("an impostor daemon = %v, want ErrAuthorityPinMismatch", err)
	}
	if got := <-received; got != 0 {
		t.Fatalf("the device sent %d bytes to a daemon it did not trust", got)
	}
}

func TestPairingRefusesACertificateNotSignedByThePinnedAuthority(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	_, parsed := rig.openWindow("viewer")
	pinned, daemonCertificate, err := (&devices.AuthorityGate{}).LoadListener(t.Context(), rig.st.PrivateDir(), time.Now(), rand.Reader, true, []string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	other := newAuthorityIn(t, t.TempDir())
	addr := fakeDaemon(t, daemonCertificate, func(conn *tls.Conn) {
		hello, helloErr := readDeviceHello(bufio.NewReader(conn))
		if helloErr != nil {
			return
		}
		csr, csrErr := x509.ParseCertificateRequest(hello.CSR)
		if csrErr != nil {
			return
		}
		forged, signErr := other.SignClient(csr, mustNewDeviceID(t), time.Now(), rand.Reader)
		if signErr != nil {
			return
		}
		writeDeviceReply(conn, deviceReply{Status: deviceStatusIssued, Certificate: forged.Raw, Authority: pinned.AuthorityCertificate().Raw})
	})
	_, err = devicelink.Pair(rig.t.Context(), addr, parsed, devices.PinOf(pinned.AuthorityCertificate()), newDeviceKey(t))
	if !errors.Is(err, devices.ErrUntrustedCertificate) {
		t.Fatalf("a certificate from another authority = %v, want ErrUntrustedCertificate", err)
	}
}

func TestTheConfiguredHostEntersTheServerCertificateSAN(t *testing.T) {
	rig := newDeviceRigAt(t, "127.0.0.2:0", time.Now, deviceWireTimeout)
	creds, _ := rig.pairAndApprove("viewer")
	if resp := deviceCommand(t, creds, rig.addr, "schedule", "list"); resp.Err != nil {
		t.Fatalf("a device verifying the configured host: %v", *resp.Err)
	}
}

func TestTheServerCertificateCoversANonLoopbackInterfaceAddress(t *testing.T) {
	host := nonLoopbackIPv4(t)
	if host == "" {
		t.Skip("no non-loopback IPv4 address on this machine")
	}
	rig := newDeviceRigAt(t, net.JoinHostPort(host, "0"), time.Now, deviceWireTimeout)
	creds, _ := rig.pairAndApprove("viewer")
	if resp := deviceCommand(t, creds, rig.addr, "schedule", "list"); resp.Err != nil {
		t.Fatalf("a device verifying the interface address %s: %v", host, *resp.Err)
	}
}

func nonLoopbackIPv4(t *testing.T) string {
	t.Helper()
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if host := bindableIPv4Of(t.Context(), iface); host != "" {
			return host
		}
	}
	return ""
}

func bindableIPv4Of(ctx context.Context, iface net.Interface) string {
	addrs, err := iface.Addrs()
	if err != nil {
		return ""
	}
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP.IsLoopback() || ipNet.IP.IsLinkLocalUnicast() || ipNet.IP.To4() == nil {
			continue
		}
		host := ipNet.IP.To4().String()
		probe, listenErr := (&net.ListenConfig{}).Listen(ctx, "tcp", net.JoinHostPort(host, "0"))
		if listenErr != nil {
			continue
		}
		obs.LogCleanup(probe.Close())
		return host
	}
	return ""
}

func TestAnUnspecifiedListenAddressIsRefused(t *testing.T) {
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, address := range []string{"0.0.0.0:0", "[::]:0", ":0"} {
		_, err := openDeviceListener(t.Context(), clitext.NewMessages(), address, st, time.Now)
		if !errors.Is(err, devices.ErrUnspecifiedHost) {
			t.Fatalf("listening on %q = %v, want ErrUnspecifiedHost", address, err)
		}
	}
}

func TestAPairingCodeIsCountedAgainstTheBurstBudgetAndRefillsSlowly(t *testing.T) {
	base := time.Now()
	var offset atomic.Int64
	rig := newDeviceRig(t, func() time.Time { return base.Add(time.Duration(offset.Load())) })
	for range pairingBurst {
		if _, err := devicelink.Pair(rig.t.Context(), rig.addr, randomPairingCode(t), rig.pin(), newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
			t.Fatalf("an attempt within the burst = %v, want the generic refusal", err)
		}
	}
	if _, err := devicelink.Pair(rig.t.Context(), rig.addr, randomPairingCode(t), rig.pin(), newDeviceKey(t)); !errors.Is(err, devices.ErrPairingThrottled) {
		t.Fatalf("an attempt past the burst = %v, want ErrPairingThrottled", err)
	}
	offset.Store(int64(pairingRefillEvery))
	if _, err := devicelink.Pair(rig.t.Context(), rig.addr, randomPairingCode(t), rig.pin(), newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
		t.Fatalf("an attempt after one refill = %v, want the generic refusal", err)
	}
}

func TestTheListenerRefusesAConnectionBeyondThePreAuthCap(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	held := make([]net.Conn, 0, maxPreAuthConns)
	t.Cleanup(func() {
		for _, conn := range held {
			obs.CloseRead(conn)
		}
	})
	for range maxPreAuthConns {
		conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", rig.addr)
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, conn)
	}
	extra, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", rig.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(extra)
	if err := extra.SetReadDeadline(time.Now().Add(deviceTestTimeout)); err != nil {
		t.Fatal(err)
	}
	_, readErr := extra.Read(make([]byte, 1))
	var timeout net.Error
	if readErr == nil || (errors.As(readErr, &timeout) && timeout.Timeout()) {
		t.Fatalf("a connection beyond the cap was left open: %v", readErr)
	}
}

func TestAPartialCommandLineDoesNotStopTheListener(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	creds, _ := rig.pairAndApprove("viewer")
	conn, err := (&tls.Dialer{Config: deviceClientTLS(creds)}).DialContext(t.Context(), "tcp", rig.addr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write([]byte(`{"channel":"comm`)); err != nil {
		t.Fatal(err)
	}
	obs.CloseRead(conn)
	if resp := deviceCommand(t, creds, rig.addr, "schedule", "list"); resp.Err != nil {
		t.Fatalf("the listener stopped after a cut line: %v", *resp.Err)
	}
}

func TestARevokedDeviceIsCutWhileItsCommandConnectionIsOpen(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	creds, _ := rig.pairAndApprove("viewer")
	conn, err := devicelink.Dial(rig.t.Context(), rig.addr, creds, devicelink.ChannelCommand)
	if err != nil {
		t.Fatalf("DialDevice command: %v", err)
	}
	defer obs.CloseRead(conn)
	rig.revoke(rig.deviceID())
	if err := conn.SetReadDeadline(time.Now().Add(deviceTestTimeout)); err != nil {
		t.Fatal(err)
	}
	_, readErr := conn.Read(make([]byte, 1))
	var timeout net.Error
	if readErr == nil || (errors.As(readErr, &timeout) && timeout.Timeout()) {
		t.Fatalf("the command connection of a revoked device stayed open: %v", readErr)
	}
}

func TestAnOversizedHelloIsRefused(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	conn := dialDaemon(t, rig.addr, rig.listener.authority.ClientPool())
	defer obs.CloseRead(conn)
	if err := conn.SetDeadline(time.Now().Add(deviceTestTimeout)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write([]byte(strings.Repeat("a", deviceHelloBytes+1024) + "\n")); err != nil {
		t.Fatal(err)
	}
	reply, err := readDeviceReply(bufio.NewReader(conn))
	if err != nil {
		t.Fatalf("reading the refusal: %v", err)
	}
	if reply.Reason != reasonMalformed {
		t.Fatalf("an oversized hello got %+v, want the malformed reason", reply)
	}
}

const (
	muteClientWireTimeout = 3 * time.Second
	muteClientReplyWait   = 30 * time.Second
)

func TestAMuteClientIsCutAfterTheWireTimeout(t *testing.T) {
	rig := newDeviceRigAt(t, "127.0.0.1:0", time.Now, muteClientWireTimeout)
	conn := dialDaemon(t, rig.addr, rig.listener.authority.ClientPool())
	defer obs.CloseRead(conn)
	if err := conn.SetReadDeadline(time.Now().Add(muteClientReplyWait)); err != nil {
		t.Fatal(err)
	}
	reply, err := readDeviceReply(bufio.NewReader(conn))
	if err != nil {
		t.Fatalf("a mute client was not cut with a reply: %v", err)
	}
	if reply.Reason != reasonMalformed {
		t.Fatalf("a mute client got %+v, want the malformed reason", reply)
	}
}

func TestTLS12IsRefused(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	config := &tls.Config{RootCAs: rig.listener.authority.ClientPool(), MaxVersion: tls.VersionTLS12}
	conn, err := (&tls.Dialer{Config: config}).DialContext(t.Context(), "tcp", rig.addr)
	if err == nil {
		obs.CloseRead(conn)
		t.Fatal("a TLS 1.2 client was accepted")
	}
}

func TestARevokedDeviceEventSubscriberIsReleased(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	creds, _ := rig.pairAndApprove("viewer")
	conn, err := devicelink.Dial(rig.t.Context(), rig.addr, creds, devicelink.ChannelEvents)
	if err != nil {
		t.Fatalf("DialDevice events: %v", err)
	}
	defer obs.CloseRead(conn)
	waitForDevice(t, func() bool { return eventSubscribers(rig.hub) == 1 })
	rig.revoke(rig.deviceID())
	waitForDevice(t, func() bool { return eventSubscribers(rig.hub) == 0 })
}

func TestAHungUpDeviceChannelReleasesItsGoroutines(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	creds, _ := rig.pairAndApprove("viewer")
	baseline := runtime.NumGoroutine()
	for range 3 {
		conn, err := devicelink.Dial(rig.t.Context(), rig.addr, creds, devicelink.ChannelEvents)
		if err != nil {
			t.Fatalf("DialDevice events: %v", err)
		}
		waitForDevice(t, func() bool { return eventSubscribers(rig.hub) == 1 })
		obs.CloseRead(conn)
		waitForDevice(t, func() bool { return eventSubscribers(rig.hub) == 0 })
	}
	waitForDevice(t, func() bool { return runtime.NumGoroutine() <= baseline })
}

func TestACommandClientThatHangsUpReleasesItsGoroutines(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	creds, _ := rig.pairAndApprove("viewer")
	baseline := runtime.NumGoroutine()
	for range 3 {
		conn, err := devicelink.Dial(rig.t.Context(), rig.addr, creds, devicelink.ChannelCommand)
		if err != nil {
			t.Fatalf("DialDevice command: %v", err)
		}
		obs.CloseRead(conn)
	}
	waitForDevice(t, func() bool { return runtime.NumGoroutine() <= baseline })
}

func TestNoVerbAnOwnerDeviceRunsReturnsASecretValue(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	creds, _ := rig.pairAndApprove("owner")
	argvs := [][]string{
		{"env", "get"},
		{"env", "get", "GATEWAY_BOT_TOKEN"},
		{"env", "request", "GATEWAY_BOT_TOKEN"},
		{"env", "set", "--key", "GATEWAY_BOT_TOKEN"},
		{"device", "list"},
		{"role", "list"},
		{"role", "show"},
		{"schedule", "list"},
	}
	for _, argv := range argvs {
		resp := deviceCommand(t, creds, rig.addr, argv...)
		if answerHolds(resp, deviceSecretValue) {
			t.Fatalf("%v returned the secret value: %+v", argv, resp)
		}
	}
}

func answerHolds(resp cmdResponse, secret string) bool {
	fields := []string{okText(resp), resp.Notice, resp.Output}
	if resp.Err != nil {
		fields = append(fields, *resp.Err)
	}
	for _, field := range fields {
		if strings.Contains(field, secret) {
			return true
		}
	}
	return false
}

func eventSubscribers(h *hub) int {
	h.eventSocket.mu.Lock()
	defer h.eventSocket.mu.Unlock()
	return len(h.eventSocket.subs)
}

func listenerCertificate(t *testing.T, stateDir, host string) tls.Certificate {
	t.Helper()
	_, certificate, err := (&devices.AuthorityGate{}).LoadListener(t.Context(), stateDir, time.Now(), rand.Reader, false, []string{host})
	if err != nil {
		t.Fatal(err)
	}
	return certificate
}

func newAuthorityIn(t *testing.T, stateDir string) *devices.Authority {
	t.Helper()
	authority, err := (&devices.AuthorityGate{}).LoadOrCreate(t.Context(), stateDir, time.Now(), rand.Reader, false)
	if err != nil {
		t.Fatal(err)
	}
	return authority
}

func fakeDaemon(t *testing.T, certificate tls.Certificate, answer func(*tls.Conn)) string {
	t.Helper()
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS13})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { obs.CloseRead(listener) })
	go func() {
		for {
			raw, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				conn, isTLS := raw.(*tls.Conn)
				if !isTLS {
					obs.CloseRead(raw)
					return
				}
				defer obs.CloseRead(conn)
				if err := conn.SetDeadline(time.Now().Add(deviceTestTimeout)); err != nil {
					return
				}
				answer(conn)
			}()
		}
	}()
	return listener.Addr().String()
}

func randomPairingCode(t *testing.T) devices.PairingCode {
	t.Helper()
	code, err := devices.NewPairingCode(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func mustNewDeviceID(t *testing.T) devices.DeviceID {
	t.Helper()
	id, err := devices.NewDeviceID(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
