package devicelink

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
)

const deviceTestTimeout = 10 * time.Second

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

type echoChannels struct{}

func (echoChannels) ServeCommands(_ context.Context, conn net.Conn, device Identity) {
	lines := bufio.NewScanner(conn)
	for lines.Scan() {
		if _, err := io.WriteString(conn, device.Device.String()+" "+lines.Text()+"\n"); err != nil {
			return
		}
	}
}

func (echoChannels) MayWatchEvents(authz.Principal) bool { return true }

func (echoChannels) AttachEvents(conn net.Conn, lost func()) (func(), <-chan struct{}) {
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		if _, err := io.Copy(io.Discard, conn); err != nil {
			obs.LogCleanup(err)
		}
		lost()
	}()
	return func() { obs.CloseRead(conn) }, finished
}

func commandOver(t *testing.T, creds Credentials, addr string) error {
	t.Helper()
	conn, err := Dial(t.Context(), addr, creds, ChannelCommand)
	if err != nil {
		return err
	}
	defer obs.CloseRead(conn)
	return askOver(conn)
}

func askOver(conn net.Conn) error {
	if err := conn.SetDeadline(time.Now().Add(deviceTestTimeout)); err != nil {
		return err
	}
	if _, err := io.WriteString(conn, "ping\n"); err != nil {
		return err
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return err
	}
	if !strings.HasSuffix(line, " ping\n") {
		return errors.New("the command channel answered " + line)
	}
	return nil
}

type deviceFixture struct {
	t     *testing.T
	st    *state.State
	desk  *devices.Desk
	clock func() time.Time
}

func newDeviceFixture(t *testing.T, clock func() time.Time) deviceFixture {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return deviceFixture{t: t, st: st, desk: devices.NewDesk(st, clock), clock: clock}
}

func (f deviceFixture) open(ctx context.Context, settings Settings, client tailscale.Client) (*Doors, error) {
	plan, err := Resolve(ctx, clitext.NewMessages(), settings, client)
	if err != nil {
		return nil, err
	}
	return Open(ctx, clitext.NewMessages(), plan, f.st, f.clock)
}

func (f deviceFixture) openBothRoutes(client tailscale.Client) *Doors {
	f.t.Helper()
	const attempts = 5
	for range attempts {
		doors, err := f.open(f.t.Context(), Settings{Listen: "127.0.0.1:0", TailnetPort: freeLocalPort(f.t)}, client)
		if err == nil {
			f.t.Cleanup(doors.Close)
			return doors
		}
		if !errors.Is(err, syscall.EADDRINUSE) {
			f.t.Fatal(err)
		}
	}
	f.t.Fatalf("no free tailnet port after %d attempts", attempts)
	return nil
}

func (f deviceFixture) serve(served *listener) deviceRig {
	f.t.Helper()
	ctx, cancel := context.WithCancel(f.t.Context())
	released := served.serve(ctx)
	f.t.Cleanup(func() {
		cancel()
		<-released
	})
	return deviceRig{deviceFixture: f, addr: served.socket.Addr().String(), authority: served.authority, listener: served}
}

type deviceRig struct {
	deviceFixture

	addr      string
	authority *devices.Authority
	listener  *listener
}

func newDeviceRig(t *testing.T, clock func() time.Time) deviceRig {
	t.Helper()
	return newDeviceRigAt(t, "127.0.0.1:0", clock, wireTimeout)
}

func newDeviceRigAt(t *testing.T, address string, clock func() time.Time, wire time.Duration) deviceRig {
	t.Helper()
	fixture := newDeviceFixture(t, clock)
	doors, err := fixture.open(t.Context(), Settings{Listen: address}, tailscale.Client{})
	if err != nil {
		t.Fatal(err)
	}
	served := doors.server.listen(doors.doors[0], doors.routes, echoChannels{})
	served.wireTimeout = wire
	return fixture.serve(served)
}

func newTailnetRig(t *testing.T, client tailscale.Client) deviceRig {
	t.Helper()
	return newTailnetRigAt(t, client, 0, time.Now)
}

func newTailnetRigAt(t *testing.T, client tailscale.Client, every time.Duration, clock func() time.Time) deviceRig {
	t.Helper()
	fixture := newDeviceFixture(t, clock)
	addresses := tailnetTestAddresses()
	loaded, err := loadServer(t.Context(), clitext.NewMessages(), fixture.st, clock, addresses.hosts())
	if err != nil {
		t.Fatal(err)
	}
	socket, err := bindTailnet(t.Context(), clitext.NewMessages(), addresses, 0)
	if err != nil {
		t.Fatal(err)
	}
	opened := door{kind: RouteTailscale, socket: socket, tailnet: &tailnetRoute{client: client, recheckEvery: every}}
	return fixture.serve(loaded.listen(opened, routesOf(loaded.authority, []door{opened}), echoChannels{}))
}

func (r deviceRig) openWindow() devices.PairingCode {
	r.t.Helper()
	opening, err := r.desk.Open(r.t.Context(), "phone", authz.RoleViewer, "")
	if err != nil {
		r.t.Fatalf("open the pairing window: %v", err)
	}
	return opening.Code
}

func (r deviceRig) approve(code devices.PairingCode) {
	r.t.Helper()
	var preview devices.Preview
	waitForDevice(r.t, func() bool {
		asked, err := r.desk.Preview(code)
		preview = asked
		return err == nil
	})
	fingerprint, err := devices.ParseFingerprint(preview.Fingerprint)
	if err != nil {
		r.t.Fatal(err)
	}
	if _, _, err := r.desk.Approve(r.t.Context(), code, fingerprint); err != nil {
		r.t.Fatalf("approve: %v", err)
	}
}

func (r deviceRig) pairAndApprove() (Credentials, devices.PairingCode) {
	r.t.Helper()
	return r.pairAndApproveWith(newDeviceKey(r.t))
}

type pairOutcome struct {
	creds Credentials
	err   error
}

func (r deviceRig) pairAndApproveWith(key *ecdsa.PrivateKey) (Credentials, devices.PairingCode) {
	r.t.Helper()
	code := r.openWindow()
	done := make(chan pairOutcome, 1)
	go func() {
		creds, err := Pair(r.t.Context(), r.addr, code, r.pin(), key)
		done <- pairOutcome{creds: creds, err: err}
	}()
	r.approve(code)
	select {
	case outcome := <-done:
		if outcome.err != nil {
			r.t.Fatalf("Pair: %v", outcome.err)
		}
		return outcome.creds, code
	case <-time.After(deviceTestTimeout):
		r.t.Fatal("the device did not receive its certificate after the approval")
	}
	return Credentials{}, devices.PairingCode{}
}

func (r deviceRig) pin() devices.AuthorityPin {
	return devices.PinOf(r.authority.AuthorityCertificate())
}

func (r deviceRig) deviceID() devices.DeviceID {
	r.t.Helper()
	registry := r.st.DeviceRegistry()
	if len(registry.Devices) == 0 {
		r.t.Fatal("no device is paired")
	}
	return registry.Devices[len(registry.Devices)-1].ID
}

func (r deviceRig) revoke(id devices.DeviceID) {
	r.t.Helper()
	if err := r.desk.Revoke(id); err != nil {
		r.t.Fatalf("revoke: %v", err)
	}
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
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	limit := time.After(deviceTestTimeout)
	for !ready() {
		select {
		case <-ticker.C:
		case <-limit:
			t.Fatal("the state the test waits for never came")
		}
	}
}

func freeLocalPort(t *testing.T) int {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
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

func errorTextIn(t *testing.T, lang i18n.Language, err error) string {
	t.Helper()
	text, known := clitext.NewMessages().ErrorText(lang, err)
	if !known {
		t.Fatalf("no text for %v", err)
	}
	return text
}
