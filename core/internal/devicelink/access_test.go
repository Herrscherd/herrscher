package devicelink

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
)

const (
	accessDialWait  = time.Second
	accessQuietWait = 100 * time.Millisecond
)

func newAccessFixture(t *testing.T, path string, settings Settings) (*Access, *state.State) {
	t.Helper()
	st, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Resolve(t.Context(), clitext.NewMessages(), settings, tailscale.Client{})
	if err != nil {
		t.Fatal(err)
	}
	access := NewAccess(clitext.NewMessages(), plan, st, st, time.Now)
	t.Cleanup(access.Close)
	return access, st
}

func TestTurningTheDoorsOffClosesThemAndOnReopensThem(t *testing.T) {
	access, _ := newAccessFixture(t, filepath.Join(t.TempDir(), "state.json"), Settings{Listen: "127.0.0.1:0"})
	if err := access.Set(t.Context(), true); err != nil {
		t.Fatalf("switch on: %v", err)
	}
	route, open := access.Status().Best()
	if !open || route.Kind != RouteDirect || len(route.Addresses) != 1 {
		t.Fatalf("the direct door is not open after switching on: %+v", access.Status())
	}
	if err := access.Set(t.Context(), false); err != nil {
		t.Fatalf("switch off: %v", err)
	}
	if _, open := access.Status().Best(); open {
		t.Fatal("a door stays open after switching off")
	}
	dialer := net.Dialer{Timeout: accessDialWait}
	if conn, err := dialer.DialContext(t.Context(), "tcp", route.Addresses[0]); err == nil {
		obs.LogCleanup(conn.Close())
		t.Fatal("the closed door still accepts a connection")
	}
	if err := access.Set(t.Context(), true); err != nil {
		t.Fatalf("switch on again: %v", err)
	}
	if _, open := access.Status().Best(); !open {
		t.Fatal("the door does not reopen after switching on again")
	}
}

func TestTurningOnWithoutAConfiguredDoorIsRefusedAndKeepsTheSwitchOff(t *testing.T) {
	access, st := newAccessFixture(t, filepath.Join(t.TempDir(), "state.json"), Settings{})
	if err := access.Set(t.Context(), false); err != nil {
		t.Fatalf("switch off: %v", err)
	}
	if err := access.Set(t.Context(), true); !errors.Is(err, ErrAccessUnconfigured) {
		t.Fatalf("switch on without a door = %v, want ErrAccessUnconfigured", err)
	}
	if st.DeviceAccessEnabled() {
		t.Fatal("the refused switch on was saved")
	}
}

func TestAClosedSwitchIsKeptAcrossRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	settings := Settings{Listen: "127.0.0.1:0"}
	access, _ := newAccessFixture(t, path, settings)
	if err := access.Set(t.Context(), false); err != nil {
		t.Fatalf("switch off: %v", err)
	}
	restarted, _ := newAccessFixture(t, path, settings)
	if err := restarted.Start(t.Context()); err != nil {
		t.Fatalf("start: %v", err)
	}
	status := restarted.Status()
	if status.Enabled {
		t.Fatal("the switch did not survive the restart")
	}
	if _, open := status.Best(); open {
		t.Fatal("a door opened at start while the switch is off")
	}
}

func TestTheCommandGateRefusesCommandsOnceShutAndDrainsTheRunningOnes(t *testing.T) {
	gate := newCommandGate()
	if !gate.enter() {
		t.Fatal("an open gate refused a command")
	}
	gate.close()
	if gate.enter() {
		t.Fatal("a shut gate admitted a command")
	}
	drained := make(chan struct{})
	go func() {
		gate.drain(commandDrainWait)
		close(drained)
	}()
	select {
	case <-drained:
		t.Fatal("the gate drained while a command still runs")
	case <-time.After(accessQuietWait):
	}
	gate.leave()
	<-drained
}

type switchOffChannels struct {
	echoChannels

	access *Access
}

func (c switchOffChannels) ServeCommands(ctx context.Context, conn net.Conn, _ Identity) {
	reply := "closed\n"
	if err := c.access.Set(ctx, false); err != nil {
		reply = err.Error() + "\n"
	}
	if _, err := io.WriteString(conn, reply); err != nil {
		obs.LogCleanup(err)
	}
}

func TestADeviceThatClosesTheDoorsGetsItsReplyAndLosesItsEvents(t *testing.T) {
	access, st := newAccessFixture(t, filepath.Join(t.TempDir(), "state.json"), Settings{Listen: "127.0.0.1:0"})
	if err := access.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	released := access.Serve(ctx, switchOffChannels{access: access})
	t.Cleanup(func() {
		cancel()
		<-released
	})
	route, open := access.Status().Best()
	if !open {
		t.Fatal("no door is open")
	}
	rig := deviceRig{
		deviceFixture: deviceFixture{t: t, st: st, desk: devices.NewDesk(st, time.Now), clock: time.Now},
		addr:          route.Addresses[0],
		authority:     access.current.doors.server.authority,
	}
	creds, _ := rig.pairAndApprove()
	events, err := Dial(t.Context(), rig.addr, creds, ChannelEvents)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(events)
	commands, err := Dial(t.Context(), rig.addr, creds, ChannelCommand)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(commands)
	limit := time.Now().Add(commandDrainWait / 2)
	if deadlineErr := errors.Join(events.SetDeadline(limit), commands.SetDeadline(limit)); deadlineErr != nil {
		t.Fatal(deadlineErr)
	}
	reply, err := bufio.NewReader(commands).ReadString('\n')
	if err != nil || reply != "closed\n" {
		t.Fatalf("the device that closed the doors read %q, %v", reply, err)
	}
	var timeout net.Error
	if _, err := events.Read(make([]byte, 1)); err == nil || errors.As(err, &timeout) && timeout.Timeout() {
		t.Fatalf("the events connection is still open: %v", err)
	}
}

type recordingChannels struct {
	served int
}

func (c *recordingChannels) ServeCommands(context.Context, net.Conn, Identity) {
	c.served++
}

func (c *recordingChannels) MayWatchEvents(authz.Principal) bool {
	return false
}

func (c *recordingChannels) AttachEvents(net.Conn, func()) (func(), <-chan struct{}) {
	return func() {}, nil
}

func TestAShutGateServesNoCommand(t *testing.T) {
	inner := &recordingChannels{}
	gate := newCommandGate()
	channels := gatedChannels{Channels: inner, gate: gate}
	channels.ServeCommands(t.Context(), nil, Identity{})
	gate.close()
	channels.ServeCommands(t.Context(), nil, Identity{})
	if inner.served != 1 {
		t.Fatalf("served %d commands, want 1: the one before the gate shut only", inner.served)
	}
}
