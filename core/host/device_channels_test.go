package host

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devicelink"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/devices/devicescmd"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	deviceTestTimeout = 10 * time.Second
	deviceSecretValue = "s3cret"
)

var pairingCodePattern = regexp.MustCompile(`[ABCDEFGHJKLMNPQRSTUVWXYZ23456789]{5}-[ABCDEFGHJKLMNPQRSTUVWXYZ23456789]{5}`)

type deviceFixture struct {
	t     *testing.T
	st    *state.State
	reg   *cli.Registry
	hub   *hub
	clock func() time.Time
}

func newDeviceFixture(t *testing.T, clock func() time.Time, adjustments ...func(*hubNeeds)) deviceFixture {
	t.Helper()
	keyring.MockInit()
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	envFile := filepath.Join(t.TempDir(), ".env")
	if err = os.WriteFile(envFile, []byte("HERRSCHER_BACKEND=banyan\nGATEWAY_BOT_TOKEN="+deviceSecretValue+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	lang := fixedLanguage(i18n.English)
	mountTestDevices(t, reg, st, clock, listeningDevices)
	if err = mountScheduleFamily(reg, clitext.NewMessages(), lang, st, fakeAgents{known: make(map[string]bool)}, serving{}.fireSchedule); err != nil {
		t.Fatal(err)
	}
	mountSettingsAt(t, reg, envFile, offlineLine{})
	watch := sessioncmd.Watch(testSessionLeafNames(), watchNeedsOf(st, eventjournal.New(time.Now())))
	if err = mountSessionFamily(reg, watch); err != nil {
		t.Fatal(err)
	}
	h := testHub(t, adjusted(hubNeeds{store: st, reg: reg, languages: spokenLanguages{fallback: fixedLanguageSource(i18n.English)}}, adjustments))
	return deviceFixture{t: t, st: st, reg: reg, hub: h, clock: clock}
}

func listeningDevices() (bool, error) { return true, nil }

func mountTestDevices(t *testing.T, reg *cli.Registry, st *state.State, clock func() time.Time, listening func() (bool, error)) {
	t.Helper()
	family, err := devicescmd.Family(devicescmd.Needs{
		Messages:    clitext.NewMessages(),
		Lang:        fixedLanguage(i18n.English),
		Desk:        devices.NewDesk(st, clock),
		Assignments: accessview.Of(st).Assignments,
		Listening:   listening,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.MountNative(family); err != nil {
		t.Fatal(err)
	}
}

type deviceRig struct {
	deviceFixture

	addr string
	pin  devices.AuthorityPin
}

func newDeviceRig(t *testing.T, adjustments ...func(*hubNeeds)) deviceRig {
	t.Helper()
	return newDeviceRigAt(t, time.Now, adjustments...)
}

func newDeviceRigAt(t *testing.T, clock func() time.Time, adjustments ...func(*hubNeeds)) deviceRig {
	t.Helper()
	rig, err := newDeviceFixture(t, clock, adjustments...).serve(devicelink.Settings{Listen: "127.0.0.1:0"}, tailscale.Client{})
	if err != nil {
		t.Fatal(err)
	}
	return rig
}

func (f deviceFixture) serve(settings devicelink.Settings, client tailscale.Client) (deviceRig, error) {
	f.t.Helper()
	plan, err := devicelink.Resolve(f.t.Context(), clitext.NewMessages(), settings, client)
	if err != nil {
		return deviceRig{}, err
	}
	doors, err := devicelink.Open(f.t.Context(), clitext.NewMessages(), plan, f.st, f.clock)
	if err != nil {
		return deviceRig{}, err
	}
	ctx, cancel := context.WithCancel(f.t.Context())
	released := doors.Serve(ctx, deviceChannels{hub: f.hub})
	f.t.Cleanup(func() {
		cancel()
		<-released
	})
	pin, err := devices.ParseAuthorityPin(doors.Routes().Authority)
	if err != nil {
		return deviceRig{}, err
	}
	return deviceRig{deviceFixture: f, addr: doors.Routes().Routes[0].Addresses[0], pin: pin}, nil
}

func (r deviceRig) openWindow(role string) devices.PairingCode {
	r.t.Helper()
	out, err := dispatchText(r.t.Context(), r.reg, []string{"device", "pair", "--role", role})
	if err != nil {
		r.t.Fatalf("device pair: %v", err)
	}
	code, err := devices.ParsePairingCode(pairingCodePattern.FindString(out))
	if err != nil {
		r.t.Fatal(err)
	}
	return code
}

type pairOutcome struct {
	creds devicelink.Credentials
	err   error
}

func (r deviceRig) pairAndApprove(role string) devicelink.Credentials {
	r.t.Helper()
	code := r.openWindow(role)
	key := newDeviceKey(r.t)
	done := make(chan pairOutcome, 1)
	go func() {
		creds, err := devicelink.Pair(r.t.Context(), r.addr, code, r.pin, key)
		done <- pairOutcome{creds: creds, err: err}
	}()
	waitForDevice(r.t, func() bool {
		registry := r.st.DeviceRegistry()
		return registry.Pairing != nil && registry.Pairing.Pending != nil
	})
	fingerprint := r.st.DeviceRegistry().Pairing.Pending.Fingerprint
	if _, err := dispatchText(r.t.Context(), r.reg, []string{"device", "approve", code.String(), "--fingerprint", fingerprint}); err != nil {
		r.t.Fatalf("device approve: %v", err)
	}
	select {
	case outcome := <-done:
		if outcome.err != nil {
			r.t.Fatalf("Pair: %v", outcome.err)
		}
		if _, err := r.st.LinkIdentities(authz.LocalPersonID, []string{r.deviceID().Principal().ID}); err != nil {
			r.t.Fatalf("link the device to the local person: %v", err)
		}
		return outcome.creds
	case <-time.After(deviceTestTimeout):
		r.t.Fatal("the device did not receive its certificate after the approval")
	}
	return devicelink.Credentials{}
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
	if _, err := dispatchText(r.t.Context(), r.reg, []string{"device", "revoke", id.String()}); err != nil {
		r.t.Fatalf("device revoke: %v", err)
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
	if !holdsWithin(t, pollEvery(t, 20*time.Millisecond), deviceTestTimeout, ready) {
		t.Fatal("the state the test waits for never came")
	}
}

func TestDevicePairShowsTheDaemonFingerprintThatPinsIt(t *testing.T) {
	rig := newDeviceRig(t)
	out, err := dispatchText(t.Context(), rig.reg, []string{"device", "pair", "--role", "viewer"})
	if err != nil {
		t.Fatalf("device pair: %v", err)
	}
	if !strings.Contains(out, rig.pin.String()) {
		t.Fatalf("device pair did not show the daemon fingerprint %q:\n%s", rig.pin, out)
	}
}

func TestDevicesAreAnnouncedUnlessTheConfigTurnsItOff(t *testing.T) {
	off := false
	if !deviceSettings(config.Config{}).Announce {
		t.Fatal("without a setting the daemon must announce itself")
	}
	if deviceSettings(config.Config{DeviceAnnounce: &off}).Announce {
		t.Fatal("a setting turned off must keep the daemon quiet")
	}
}

func TestAStuckTailscaledIsNamedWithItsRemedyAndItsDeadline(t *testing.T) {
	messages := clitext.NewMessages()
	stuck := &tailscale.TimeoutError{After: 5 * time.Second, Err: tailscale.ErrTimeout}
	err := messages.CausedFailure(i18n.English, stuck, clitext.ServeDeviceTailscale, nil)
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		text := errortext.Localize(messages, lang, err).Error()
		for _, want := range []string{"tailscale status", "deviceTailscale", clitext.FormatDuration(lang, stuck.After)} {
			if !strings.Contains(text, want) {
				t.Errorf("%s text for a silent tailscaled = %q, want %q", lang, text, want)
			}
		}
	}
}

func okText(resp protocol.CommandResponse) string {
	if resp.Ok == nil {
		return ""
	}
	return *resp.Ok
}

func deviceCommand(t *testing.T, creds devicelink.Credentials, addr string, argv ...string) protocol.CommandResponse {
	t.Helper()
	conn, err := devicelink.Dial(t.Context(), addr, creds, devicelink.ChannelCommand)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer obs.CloseRead(conn)
	return writeCommand(t, conn, argv...)
}

func writeCommand(t *testing.T, conn net.Conn, argv ...string) protocol.CommandResponse {
	t.Helper()
	payload, err := json.Marshal(protocol.CommandRequest{Argv: argv})
	if err != nil {
		t.Fatal(err)
	}
	return writeRawCommand(t, conn, payload)
}

func writeRawCommand(t *testing.T, conn net.Conn, payload []byte) protocol.CommandResponse {
	t.Helper()
	if _, err := conn.Write(append(payload, '\n')); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		t.Fatalf("reading the answer: %v", err)
	}
	var resp protocol.CommandResponse
	if err := json.Unmarshal(line, &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestADeviceReceivesItsCertificateThroughTheListenerAndRunsItsRoleOnly(t *testing.T) {
	rig := newDeviceRig(t)
	creds := rig.pairAndApprove("viewer")

	if resp := deviceCommand(t, creds, rig.addr, "schedule", "list"); resp.Err != nil {
		t.Fatalf("a viewer must run a read verb: %v", *resp.Err)
	}
	resp := deviceCommand(t, creds, rig.addr, "schedule", "add")
	if resp.Err == nil || !strings.Contains(*resp.Err, "schedule add") {
		t.Fatalf("a viewer ran an operator verb: %+v", resp)
	}
}

func TestAViewerCannotWriteASecretNorReadItBack(t *testing.T) {
	rig := newDeviceRig(t)
	creds := rig.pairAndApprove("viewer")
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
	if got := okText(resp); got != "GATEWAY_BOT_TOKEN=(set, hidden)" {
		t.Fatalf("a viewer's env get = %q, want the hidden placeholder", got)
	}
}

func TestAnOwnerDeviceWritesASecretButGetsItHidden(t *testing.T) {
	rig := newDeviceRig(t)
	creds := rig.pairAndApprove("owner")
	if resp := deviceCommand(t, creds, rig.addr, "env", "set", "--key", "GATEWAY_BOT_TOKEN", "--value", "nouveau"); resp.Err != nil {
		t.Fatalf("owner env set: %v", *resp.Err)
	}
	resp := deviceCommand(t, creds, rig.addr, "env", "get", "GATEWAY_BOT_TOKEN")
	if resp.Err != nil {
		t.Fatalf("owner env get: %v", *resp.Err)
	}
	if strings.Contains(okText(resp), "nouveau") || !strings.Contains(okText(resp), "(set, hidden)") {
		t.Fatalf("owner env get showed the secret: %q", okText(resp))
	}
}

func TestARevokedDeviceEventSubscriberIsReleased(t *testing.T) {
	rig := newDeviceRig(t)
	creds := rig.pairAndApprove("viewer")
	conn, err := devicelink.Dial(rig.t.Context(), rig.addr, creds, devicelink.ChannelEvents)
	if err != nil {
		t.Fatalf("Dial events: %v", err)
	}
	defer obs.CloseRead(conn)
	awaitLiveEvents(t, rig.hub, conn)
	rig.revoke(rig.deviceID())
	if err := conn.SetReadDeadline(time.Now().Add(deviceTestTimeout)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, conn); errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("the daemon kept the events channel of a revoked device open")
	}
}

func TestAHungUpDeviceChannelReleasesItsGoroutines(t *testing.T) {
	rig := newDeviceRig(t)
	creds := rig.pairAndApprove("viewer")
	baseline := runtime.NumGoroutine()
	for range 3 {
		conn, err := devicelink.Dial(rig.t.Context(), rig.addr, creds, devicelink.ChannelEvents)
		if err != nil {
			t.Fatalf("Dial events: %v", err)
		}
		awaitLiveEvents(t, rig.hub, conn)
		obs.CloseRead(conn)
	}
	waitForDevice(t, func() bool { return runtime.NumGoroutine() <= baseline })
}

func TestACommandClientThatHangsUpReleasesItsGoroutines(t *testing.T) {
	rig := newDeviceRig(t)
	creds := rig.pairAndApprove("viewer")
	baseline := runtime.NumGoroutine()
	for range 3 {
		conn, err := devicelink.Dial(rig.t.Context(), rig.addr, creds, devicelink.ChannelCommand)
		if err != nil {
			t.Fatalf("Dial command: %v", err)
		}
		obs.CloseRead(conn)
	}
	waitForDevice(t, func() bool { return runtime.NumGoroutine() <= baseline })
}

func TestNoVerbAnOwnerDeviceRunsReturnsASecretValue(t *testing.T) {
	rig := newDeviceRig(t)
	creds := rig.pairAndApprove("owner")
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

func answerHolds(resp protocol.CommandResponse, secret string) bool {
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

func awaitLiveEvents(t *testing.T, h *hub, conn net.Conn) {
	t.Helper()
	arrived := make(chan error, 1)
	go func() {
		_, err := bufio.NewReader(conn).ReadBytes('\n')
		arrived <- err
	}()
	waitForDevice(t, func() bool {
		h.sessions.events.Publish("s1", contracts.Event{T: eventwire.EventStatus, Text: "live"})
		select {
		case err := <-arrived:
			if err != nil {
				t.Fatalf("read a live event: %v", err)
			}
			return true
		default:
			return false
		}
	})
}
