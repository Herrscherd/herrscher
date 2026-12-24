package host

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/devicelink"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

const deviceTestTimeout = 10 * time.Second

type deviceRig struct {
	t        *testing.T
	st       *state.State
	reg      *cli.Registry
	hub      *hub
	addr     string
	envFile  string
	listener *deviceListener
}

func newDeviceRig(t *testing.T, clock func() time.Time) deviceRig {
	t.Helper()
	return newDeviceRigAt(t, "127.0.0.1:0", clock, deviceWireTimeout)
}

func newDeviceRigAt(t *testing.T, address string, clock func() time.Time, wire time.Duration) deviceRig {
	t.Helper()
	fixture := newDeviceFixtureAt(t, clock)
	ctx, cancel := context.WithCancel(t.Context())
	listener, err := openDeviceListener(ctx, clitext.NewMessages(), address, fixture.st, clock)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	listener.wireTimeout = wire
	released := serveDevices(ctx, listener, fixture.hub)
	t.Cleanup(func() {
		cancel()
		<-released
	})
	return fixture.rig(listener.listener.Addr().String(), listener)
}

type deviceFixture struct {
	t       *testing.T
	st      *state.State
	reg     *cli.Registry
	hub     *hub
	envFile string
}

func newDeviceFixture(t *testing.T) deviceFixture {
	t.Helper()
	return newDeviceFixtureAt(t, time.Now)
}

func newDeviceFixtureAt(t *testing.T, clock func() time.Time) deviceFixture {
	t.Helper()
	keyring.MockInit()
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	envFile := filepath.Join(t.TempDir(), ".env")
	if err = os.WriteFile(envFile, []byte("HERRSCHER_BACKEND=banyan\nGATEWAY_BOT_TOKEN=s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	lang := fixedLanguage(i18n.English)
	if err = mountDeviceFamily(reg, clitext.NewMessages(), lang, st, clock, listeningDevices, nil); err != nil {
		t.Fatal(err)
	}
	if err = mountScheduleFamily(reg, clitext.NewMessages(), lang, st, fakeAgents{known: make(map[string]bool)}, &schedulerSlot{}); err != nil {
		t.Fatal(err)
	}
	mountEnvFamily(t, reg, envFile, &noticeSlot{})
	watch, err := sessionWatchNode(clitext.NewMessages(), st, newEventJournal())
	if err != nil {
		t.Fatal(err)
	}
	if err = mountSessionFamily(reg, watch); err != nil {
		t.Fatal(err)
	}
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, lang: i18n.English, live: make(map[string]liveSession)})
	h.eventSocket = newJournaledEventSocket(h.eventJournal())
	return deviceFixture{t: t, st: st, reg: reg, hub: h, envFile: envFile}
}

func (f deviceFixture) rig(addr string, listener *deviceListener) deviceRig {
	return deviceRig{t: f.t, st: f.st, reg: f.reg, hub: f.hub, addr: addr, envFile: f.envFile, listener: listener}
}

func listeningDevices() (bool, error) { return true, nil }

type pairOutcome struct {
	creds devicelink.Credentials
	err   error
}

func (r deviceRig) openWindow(role string) (string, devices.PairingCode) {
	r.t.Helper()
	out, err := dispatchDevice(r.t, r.reg, "device", "pair", "--role", role)
	if err != nil {
		r.t.Fatalf("device pair: %v", err)
	}
	code := pairingCodePattern.FindString(out)
	parsed, err := devices.ParsePairingCode(code)
	if err != nil {
		r.t.Fatal(err)
	}
	return code, parsed
}

func (r deviceRig) pairAndApprove(role string) (devicelink.Credentials, devices.PairingCode) {
	r.t.Helper()
	return r.pairAndApproveWith(role, newDeviceKey(r.t))
}

func (r deviceRig) pairAndApproveWith(role string, key *ecdsa.PrivateKey) (devicelink.Credentials, devices.PairingCode) {
	r.t.Helper()
	code, parsed := r.openWindow(role)
	done := make(chan pairOutcome, 1)
	go func() {
		creds, err := devicelink.Pair(r.t.Context(), r.addr, parsed, r.pin(), key)
		done <- pairOutcome{creds: creds, err: err}
	}()
	waitForDevice(r.t, func() bool {
		registry := r.st.DeviceRegistry()
		return registry.Pairing != nil && registry.Pairing.Pending != nil
	})
	fingerprint := r.st.DeviceRegistry().Pairing.Pending.Fingerprint
	if _, err := dispatchDevice(r.t, r.reg, "device", "approve", code, "--fingerprint", fingerprint); err != nil {
		r.t.Fatalf("device approve: %v", err)
	}
	select {
	case outcome := <-done:
		if outcome.err != nil {
			r.t.Fatalf("PairDevice: %v", outcome.err)
		}
		if _, err := r.st.LinkIdentities(authz.LocalPersonID, []string{r.deviceID().Principal().ID}); err != nil {
			r.t.Fatalf("link the device to the local person: %v", err)
		}
		return outcome.creds, parsed
	case <-time.After(deviceTestTimeout):
		r.t.Fatal("the device did not receive its certificate after the approval")
	}
	return devicelink.Credentials{}, devices.PairingCode{}
}

func (r deviceRig) pin() devices.AuthorityPin {
	return devices.PinOf(r.listener.authority.AuthorityCertificate())
}

func (r deviceRig) deviceID() devices.DeviceID {
	r.t.Helper()
	registry := r.st.DeviceRegistry()
	if len(registry.Devices) == 0 {
		r.t.Fatal("no device is paired")
	}
	return registry.Devices[len(registry.Devices)-1].ID
}

func newDeviceKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func waitForDevice(t *testing.T, ready func() bool) {
	t.Helper()
	if !holdsWithin(t, pollEvery(t, 20*time.Millisecond), deviceTestTimeout, ready) {
		t.Fatal("the state the test waits for never came")
	}
}

func okText(resp cmdResponse) string {
	if resp.Ok == nil {
		return ""
	}
	return *resp.Ok
}

func deviceCommand(t *testing.T, creds devicelink.Credentials, addr string, argv ...string) cmdResponse {
	t.Helper()
	conn, err := devicelink.Dial(t.Context(), addr, creds, devicelink.ChannelCommand)
	if err != nil {
		t.Fatalf("DialDevice: %v", err)
	}
	defer obs.CloseRead(conn)
	return writeCommand(t, conn, argv...)
}

func writeCommand(t *testing.T, conn net.Conn, argv ...string) cmdResponse {
	t.Helper()
	payload, err := json.Marshal(cmdRequest{Argv: argv})
	if err != nil {
		t.Fatal(err)
	}
	return writeRawCommand(t, conn, payload)
}

func writeRawCommand(t *testing.T, conn net.Conn, payload []byte) cmdResponse {
	t.Helper()
	if _, err := conn.Write(append(payload, '\n')); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		t.Fatalf("reading the answer: %v", err)
	}
	var resp cmdResponse
	if err := json.Unmarshal(line, &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestTheListenerIsOffWhenNoAddressIsSet(t *testing.T) {
	released := serveDevices(t.Context(), nil, nil)
	select {
	case <-released:
	default:
		t.Fatal("without an address there is no listener, so nothing must be running")
	}
}

func TestADeviceReceivesItsCertificateThroughTheListenerAndRunsItsRoleOnly(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	creds, _ := rig.pairAndApprove("viewer")

	if resp := deviceCommand(t, creds, rig.addr, "schedule", "list"); resp.Err != nil {
		t.Fatalf("a viewer must run a read verb: %v", *resp.Err)
	}
	resp := deviceCommand(t, creds, rig.addr, "schedule", "add")
	if resp.Err == nil || !strings.Contains(*resp.Err, "schedule add") {
		t.Fatalf("a viewer ran an operator verb: %+v", resp)
	}
}

func TestAnUnpairedConnectionCanOnlyPair(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	conn := dialDaemon(t, rig.addr, rig.listener.authority.ClientPool())
	defer obs.CloseRead(conn)
	payload, err := json.Marshal(deviceHello{Channel: devicelink.ChannelCommand})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Write(append(payload, '\n')); err != nil {
		t.Fatal(err)
	}
	reply, err := readDeviceReply(bufio.NewReader(conn))
	if err != nil {
		t.Fatal(err)
	}
	if reply.Status == deviceStatusOpen || reply.Reason == "" {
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
	_, parsed := rig.openWindow("viewer")
	later.Store(true)
	if err := pairWithin(t, rig, parsed, newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
		t.Fatalf("an expired code = %v, want the generic refusal", err)
	}
	if n := len(rig.st.DeviceRegistry().Devices); n != 0 {
		t.Fatalf("an expired code enrolled %d devices, want none", n)
	}
}

func TestAWrongPairingCodeIsRefusedAndCounted(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	_, parsed := rig.openWindow("viewer")
	wrong, err := devices.ParsePairingCode(wrongCodeLike(parsed.String()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := devicelink.Pair(rig.t.Context(), rig.addr, wrong, rig.pin(), newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
		t.Fatalf("a wrong code = %v, want ErrWrongCode", err)
	}
	if rig.st.DeviceRegistry().Pairing.Failures != 1 {
		t.Fatal("a wrong code must count as one attempt against the window")
	}
}

func TestACollectedCodeCannotBeReplayed(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	_, parsed := rig.pairAndApprove("viewer")
	if _, err := devicelink.Pair(rig.t.Context(), rig.addr, parsed, rig.pin(), newDeviceKey(t)); !errors.Is(err, devices.ErrDaemonRefused) {
		t.Fatalf("a replayed code = %v, want ErrNoPairingWindow", err)
	}
}

func TestSeenIsRecordedOnEachAuthenticatedConnection(t *testing.T) {
	clock := &steppedClock{now: time.Now()}
	rig := newDeviceRig(t, clock.Now)
	creds, _ := rig.pairAndApprove("viewer")
	clock.advance(time.Hour)
	seenAt := clock.Now()
	if resp := deviceCommand(t, creds, rig.addr, "schedule", "list"); resp.Err != nil {
		t.Fatalf("schedule list: %v", *resp.Err)
	}
	device := rig.st.DeviceRegistry().Devices[0]
	if !device.LastSeen.Equal(seenAt) {
		t.Fatalf("LastSeen = %v, want the connection instant %v", device.LastSeen, seenAt)
	}
}

func TestARevokedDeviceCannotConnectAgain(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	creds, _ := rig.pairAndApprove("viewer")
	rig.revoke(rig.deviceID())
	_, err := devicelink.Dial(rig.t.Context(), rig.addr, creds, devicelink.ChannelCommand)
	if !errors.Is(err, devices.ErrDeviceRevoked) {
		t.Fatalf("a revoked device dialled = %v, want ErrDeviceRevoked", err)
	}
}

func TestARevokedDeviceIsCutOffWhileItsEventsAreOpen(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	creds, _ := rig.pairAndApprove("viewer")
	conn, err := devicelink.Dial(rig.t.Context(), rig.addr, creds, devicelink.ChannelEvents)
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

func TestAViewerCannotWriteASecretNorReadItBack(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	creds, _ := rig.pairAndApprove("viewer")
	dir := os.Getenv("HERRSCHER_STATE_DIR")
	resp := deviceCommand(t, creds, rig.addr, "env", "set", "--key", "GATEWAY_BOT_TOKEN", "--value", "intrus")
	if resp.Err == nil || !strings.Contains(*resp.Err, "needs the `operator` role") || !strings.Contains(*resp.Err, "has `viewer`") {
		t.Fatalf("a viewer's env set was not refused by the role check: %+v", resp)
	}
	opened, err := vault.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := opened.Value(vault.EnvName("GATEWAY_BOT_TOKEN")); !errors.Is(err, vault.ErrNotFound) {
		t.Fatalf("the vault changed after a refused write: %q, %v", got, err)
	}
	seeded := func(v *vault.Editor) error {
		return v.Set(vault.EnvName("GATEWAY_BOT_TOKEN"), vault.EnvKind, "s3cret-value")
	}
	if err := vault.Edit(t.Context(), dir, true, seeded); err != nil {
		t.Fatal(err)
	}
	resp = deviceCommand(t, creds, rig.addr, "env", "get", "GATEWAY_BOT_TOKEN")
	if resp.Err != nil {
		t.Fatalf("a viewer could not read a secret's presence: %v", *resp.Err)
	}
	if got := okText(resp); got != "GATEWAY_BOT_TOKEN="+hiddenEnvValue {
		t.Fatalf("a viewer's env get = %q, want the hidden placeholder", got)
	}
}

func TestAnOwnerDeviceWritesASecretButGetsItHidden(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	creds, _ := rig.pairAndApprove("owner")
	if resp := deviceCommand(t, creds, rig.addr, "env", "set", "--key", "GATEWAY_BOT_TOKEN", "--value", "nouveau"); resp.Err != nil {
		t.Fatalf("owner env set: %v", *resp.Err)
	}
	resp := deviceCommand(t, creds, rig.addr, "env", "get", "GATEWAY_BOT_TOKEN")
	if resp.Err != nil {
		t.Fatalf("owner env get: %v", *resp.Err)
	}
	if strings.Contains(okText(resp), "nouveau") || !strings.Contains(okText(resp), hiddenEnvValue) {
		t.Fatalf("owner env get showed the secret: %q", okText(resp))
	}
}

func TestAListenerRefusesToStartWithoutAValidAuthority(t *testing.T) {
	rig := newDeviceRig(t, time.Now)
	rig.pairAndApprove("viewer")
	keyPath := filepath.Join(rig.st.PrivateDir(), "devices", "authority-key.pem")
	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	_, err := openDeviceListener(t.Context(), clitext.NewMessages(), "127.0.0.1:0", rig.st, time.Now)
	if !errors.Is(err, devices.ErrAuthorityFiles) {
		t.Fatalf("a listener on a broken authority = %v, want ErrAuthorityFiles", err)
	}
}

func TestTheListenerStopsAndClosesItsConnections(t *testing.T) {
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: cli.NewRegistry(clitext.NewMessages()), live: make(map[string]liveSession)})
	h.eventSocket = newJournaledEventSocket(h.eventJournal())
	ctx, cancel := context.WithCancel(t.Context())
	listener, err := openDeviceListener(ctx, clitext.NewMessages(), "127.0.0.1:0", st, time.Now)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	released := serveDevices(ctx, listener, h)
	conn := dialDaemon(t, listener.listener.Addr().String(), listener.authority.ClientPool())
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

func (r deviceRig) revoke(id devices.DeviceID) {
	r.t.Helper()
	if err := r.st.UpdateDevices(time.Now(), func(registry *devices.Registry) error {
		return registry.Revoke(time.Now(), id)
	}); err != nil {
		r.t.Fatalf("revoke: %v", err)
	}
}
