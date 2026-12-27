//go:build !windows

package host

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/daemonsocket"
	"github.com/Herrscherd/herrscher/core/internal/session/presence"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/daemontest"
)

func hangUp(net.Conn) {}

func isTaken(err error) bool {
	_, taken := errors.AsType[*daemonsocket.TakenError](err)
	return taken
}

func assertTaken(t *testing.T, err error) {
	t.Helper()
	if !isTaken(err) {
		t.Fatalf("error = %v, want the socket another daemon serves", err)
	}
}

func TestADaemonRefusesAnInstanceWhoseCommandSocketIsTaken(t *testing.T) {
	layout := isolatedRuntimeDir(t)
	daemontest.Handle(t, daemonlink.CommandPath(layout, "t1"), hangUp)
	_, err := claimInstance(t.Context(), layout, "t1")
	assertTaken(t, err)
}

func TestADaemonRefusesAnInstanceWhoseEventsSocketIsTaken(t *testing.T) {
	layout := isolatedRuntimeDir(t)
	daemontest.Handle(t, daemonlink.EventsPath(layout, "t2"), hangUp)
	_, err := claimInstance(t.Context(), layout, "t2")
	assertTaken(t, err)
}

func TestServeHubSocketsStopsTheDaemonOnATakenEventsSocket(t *testing.T) {
	layout := isolatedRuntimeDir(t)
	daemontest.Handle(t, daemonlink.EventsPath(layout, "t3"), hangUp)
	_, err := serveHubSockets(context.Background(), layout, "t3", testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard}))
	assertTaken(t, err)
}

func TestServeHubSocketsStopsTheDaemonOnATakenCommandSocket(t *testing.T) {
	layout := isolatedRuntimeDir(t)
	daemontest.Handle(t, daemonlink.CommandPath(layout, "t4"), hangUp)
	_, err := serveHubSockets(context.Background(), layout, "t4", testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard}))
	assertTaken(t, err)
}

func TestServeHubSocketsReleaseKeepsItsFilesInPlace(t *testing.T) {
	layout := isolatedRuntimeDir(t)
	ctx, cancel := context.WithCancel(context.Background())
	released, err := serveHubSockets(ctx, layout, "t6", testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard}))
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case <-released:
	case <-time.After(5 * time.Second):
		t.Fatal("serveHubSockets did not report its sockets released after shutdown")
	}
	for _, path := range []string{daemonlink.CommandPath(layout, "t6"), daemonlink.EventsPath(layout, "t6")} {
		assertSocketFile(t, path)
		if socketAnswers(t, layout, path) {
			t.Fatalf("socket %q still answers after its release was reported", path)
		}
	}
}

func TestRemoveSocketsRemovesOnlyTheSocketsOfThisInstance(t *testing.T) {
	layout := isolatedRuntimeDir(t)
	h := testHub(t, &hub{messages: clitext.NewMessages(), runtime: layout, instanceID: "t12"})
	h.noteListened("alpha")
	h.noteListened("absent")
	owned := []string{
		daemonlink.CommandPath(layout, "t12"),
		daemonlink.SessionCommandPath(layout, "t12", "alpha"),
		control.SocketPath(layout, "t12", "alpha"),
	}
	for _, path := range owned {
		daemontest.Dead(t, path)
	}
	outsider := daemonlink.CommandPath(layout, "t13")
	daemontest.Dead(t, outsider)
	regular := daemonlink.EventsPath(layout, "t12")
	if err := os.WriteFile(regular, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := h.closeAndRemoveSockets(); err != nil {
		t.Fatalf("closeAndRemoveSockets: %v", err)
	}
	for _, path := range owned {
		assertAbsent(t, path)
	}
	assertSocketFile(t, outsider)
	if _, err := os.Lstat(regular); err != nil {
		t.Fatalf("a regular file at a socket path was removed: %v", err)
	}
}

func TestInstanceStopRemovesItsOwnSocketFiles(t *testing.T) {
	layout := isolatedRuntimeDir(t)
	h := testHub(t, &hub{messages: clitext.NewMessages(), runtime: layout, instanceID: "t15", warnings: io.Discard})
	ctx, cancel := context.WithCancel(context.Background())
	released, err := serveHubSockets(ctx, layout, "t15", h)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case <-released:
	case <-time.After(5 * time.Second):
		t.Fatal("serveHubSockets did not report its sockets released after shutdown")
	}
	if err := h.closeAndRemoveSockets(); err != nil {
		t.Fatalf("closeAndRemoveSockets at instance stop: %v", err)
	}
	for _, path := range []string{daemonlink.CommandPath(layout, "t15"), daemonlink.EventsPath(layout, "t15")} {
		assertAbsent(t, path)
	}
}

func TestAStoppedDaemonOpensNoSession(t *testing.T) {
	stops := map[string]func(*hub) error{
		"StopLive": func(h *hub) error {
			h.presence.StopLive()
			return nil
		},
		"closeAndRemoveSockets": (*hub).closeAndRemoveSockets,
	}
	for name, stop := range stops {
		t.Run(name, func(t *testing.T) {
			layout := isolatedRuntimeDir(t)
			st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
			if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", ChannelID: "c1"}, nil); err != nil {
				t.Fatal(err)
			}
			h := testHub(t, &hub{messages: clitext.NewMessages(), runtime: layout, instanceID: "t16", warnings: io.Discard, st: st})
			if err := stop(h); err != nil {
				t.Fatal(err)
			}
			if err := h.presence.Resume("alpha"); !errors.Is(err, presence.ErrClosed) {
				t.Fatalf("Resume after the stop = %v, want presence.ErrClosed", err)
			}
			if err := h.closeAndRemoveSockets(); err != nil {
				t.Fatalf("closeAndRemoveSockets: %v", err)
			}
			assertAbsent(t, control.SocketPath(layout, "t16", "alpha"))
			assertAbsent(t, daemonlink.SessionCommandPath(layout, "t16", "alpha"))
		})
	}
}

func assertSocketFile(t *testing.T, path string) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("socket file %q is gone: %v", path, err)
	}
	if info.Mode()&os.ModeSocket == 0 {
		t.Fatalf("%q is not a socket file: mode %v", path, info.Mode())
	}
}

func assertAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%q is still on disk: %v", path, err)
	}
}
