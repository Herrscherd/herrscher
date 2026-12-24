package devicelink

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
)

func TestWithoutAnyRouteNothingRunsAndTailscaledIsNotAsked(t *testing.T) {
	doors, err := newDeviceFixture(t, time.Now).open(t.Context(), Settings{}, tailscale.Client{Socket: filepath.Join(t.TempDir(), "absent.sock")})
	if err != nil || len(doors.doors) != 0 {
		t.Fatalf("got %v, %v; want no route and no look at tailscaled", doors, err)
	}
	select {
	case <-doors.Serve(t.Context(), echoChannels{}):
	case <-time.After(deviceTestTimeout):
		t.Fatal("without a route there is no listener, so nothing must be running")
	}
}

func TestAnUnpairedConnectionCanOnlyPair(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	conn := dialDaemon(t, rig.addr, rig.authority.ClientPool())
	defer obs.CloseRead(conn)
	payload, err := json.Marshal(deviceHello{Channel: ChannelCommand})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Write(append(payload, '\n')); err != nil {
		t.Fatal(err)
	}
	reply, err := readReply(bufio.NewReader(conn))
	if err != nil {
		t.Fatal(err)
	}
	if reply.Status == statusOpen || reply.Reason == "" {
		t.Fatalf("an unpaired connection opened a channel: %+v", reply)
	}
}

func TestAPairingCodeIsRefusedOnceItsWindowHasExpired(t *testing.T) {
	var later atomic.Bool
	rig := newDeviceRig(t, func() time.Time {
		if later.Load() {
			return time.Now().Add(11 * time.Minute)
		}
		return time.Now()
	})
	code := rig.openWindow()
	later.Store(true)
	if err := pairWithin(t, rig, code, newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
		t.Fatalf("an expired code = %v, want the generic refusal", err)
	}
	if n := len(rig.st.DeviceRegistry().Devices); n != 0 {
		t.Fatalf("an expired code enrolled %d devices, want none", n)
	}
}

func TestAWrongPairingCodeIsRefusedAndCounted(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	code := rig.openWindow()
	wrong, err := devices.ParsePairingCode(wrongCodeLike(code.String()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Pair(rig.t.Context(), rig.addr, wrong, rig.pin(), newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
		t.Fatalf("a wrong code = %v, want ErrWrongCode", err)
	}
	if rig.st.DeviceRegistry().Pairing.Failures != 1 {
		t.Fatal("a wrong code must count as one attempt against the window")
	}
}

func TestACollectedCodeCannotBeReplayed(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	_, code := rig.pairAndApprove()
	if _, err := Pair(rig.t.Context(), rig.addr, code, rig.pin(), newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
		t.Fatalf("a replayed code = %v, want ErrNoPairingWindow", err)
	}
}

func TestSeenIsRecordedOnEachAuthenticatedConnection(t *testing.T) {
	clock := newStepClock(time.Now())
	rig := newDeviceRig(t, clock.Now)
	creds, _ := rig.pairAndApprove()
	clock.Set(clock.Now().Add(time.Hour))
	seenAt := clock.Now()
	if err := commandOver(t, creds, rig.addr); err != nil {
		t.Fatalf("schedule list: %v", err)
	}
	device := rig.st.DeviceRegistry().Devices[0]
	if !device.LastSeen.Equal(seenAt) {
		t.Fatalf("LastSeen = %v, want the connection instant %v", device.LastSeen, seenAt)
	}
}

func TestARevokedDeviceCannotConnectAgain(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	creds, _ := rig.pairAndApprove()
	rig.revoke(rig.deviceID())
	_, err := Dial(rig.t.Context(), rig.addr, creds, ChannelCommand)
	if !errors.Is(err, devices.ErrDeviceRevoked) {
		t.Fatalf("a revoked device dialled = %v, want ErrDeviceRevoked", err)
	}
}

func TestARevokedDeviceIsCutOffWhileItsEventsAreOpen(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	creds, _ := rig.pairAndApprove()
	conn, err := Dial(rig.t.Context(), rig.addr, creds, ChannelEvents)
	if err != nil {
		t.Fatalf("DialDevice events: %v", err)
	}
	defer obs.CloseRead(conn)
	rig.revoke(rig.deviceID())
	if err := conn.SetReadDeadline(time.Now().Add(deviceTestTimeout)); err != nil {
		t.Fatal(err)
	}
	_, readErr := conn.Read(make([]byte, 1))
	var timeout net.Error
	if readErr == nil || (errors.As(readErr, &timeout) && timeout.Timeout()) {
		t.Fatalf("the events of a revoked device stayed open: %v", readErr)
	}
}

func TestAListenerRefusesToStartWithoutAValidAuthority(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	rig.pairAndApprove()
	keyPath := filepath.Join(rig.st.PrivateDir(), "devices", "authority-key.pem")
	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	_, err := rig.open(t.Context(), Settings{Listen: "127.0.0.1:0"}, tailscale.Client{})
	if !errors.Is(err, devices.ErrAuthorityFiles) {
		t.Fatalf("a listener on a broken authority = %v, want ErrAuthorityFiles", err)
	}
}

func TestTheListenerStopsAndClosesItsConnections(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	doors, err := newDeviceFixture(t, time.Now).open(ctx, Settings{Listen: "127.0.0.1:0"}, tailscale.Client{})
	if err != nil {
		t.Fatal(err)
	}
	released := doors.Serve(ctx, echoChannels{})
	conn := dialDaemon(t, doors.doors[0].socket.Addr().String(), doors.server.authority.ClientPool())
	defer obs.CloseRead(conn)
	cancel()
	select {
	case <-released:
	case <-time.After(deviceTestTimeout):
		t.Fatal("the listener did not stop with its hub")
	}
	if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, readErr := conn.Read(make([]byte, 1)); readErr == nil {
		t.Fatal("an open connection survived the shutdown")
	}
}

func dialDaemon(t *testing.T, addr string, roots *x509.CertPool) net.Conn {
	t.Helper()
	conn, err := (&tls.Dialer{Config: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}}).DialContext(t.Context(), "tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestFifthWrongPairingCodeClosesTheWindowAtTheListener(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	code := rig.openWindow()
	for attempt := 1; attempt <= 5; attempt++ {
		wrong, err := devices.ParsePairingCode(wrongCodeLike(code.String()))
		if err != nil {
			t.Fatal(err)
		}
		if err := pairWithin(t, rig, wrong, newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
			t.Fatalf("wrong code %d = %v, want the generic refusal", attempt, err)
		}
	}
	if err := pairWithin(t, rig, code, newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
		t.Fatalf("the right code after five wrong ones = %v, want the generic refusal", err)
	}
	if n := len(rig.st.DeviceRegistry().Devices); n != 0 {
		t.Fatalf("a window closed by wrong codes enrolled %d devices", n)
	}
}

func pairWithin(t *testing.T, rig deviceRig, code devices.PairingCode, key *ecdsa.PrivateKey) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(rig.t.Context(), deviceTestTimeout)
	defer cancel()
	_, err := Pair(ctx, rig.addr, code, rig.pin(), key)
	return err
}

func wrongCodeLike(code string) string {
	if strings.HasPrefix(code, "A") {
		return "B" + code[1:]
	}
	return "A" + code[1:]
}
