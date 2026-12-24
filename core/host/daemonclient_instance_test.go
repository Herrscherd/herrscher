package host

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestServedInstanceIDPrefersTheFrozenID(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(p)
	if err := st.SetInstanceID("u03787009"); err != nil {
		t.Fatal(err)
	}
	if got, err := ServedInstanceID(p, ""); err != nil || got != "u03787009" {
		t.Fatalf("ServedInstanceID = %q, %v, want the id the daemon froze", got, err)
	}
	if got, err := ServedInstanceID(p, "something-else"); err != nil || got != "u03787009" {
		t.Fatalf("ServedInstanceID = %q, %v, want the stored id to win", got, err)
	}
}

func TestServedInstanceIDFallsBackWhenNoStateExists(t *testing.T) {
	p := filepath.Join(t.TempDir(), "absent.json")
	if got, err := ServedInstanceID(p, "explicit"); err != nil || got != "explicit" {
		t.Fatalf("ServedInstanceID = %q, %v, want the caller's own id", got, err)
	}
}

func TestAForwardedVerbReportsAnUnreadableStateAsHandled(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, handled, err := ForwardToDaemon(t.Context(), clitext.NewMessages(), isolatedRuntimeDir(t), p, "fallback", []string{"some-verb"})
	if !handled || err == nil {
		t.Fatalf("ForwardToDaemon = handled %v, %v, want the unreadable state reported as handled with its error", handled, err)
	}
}

func TestAClientWithoutAnInstanceIDDialsNoSocket(t *testing.T) {
	t.Setenv(control.CommandSocketVar, "")
	layout := isolatedRuntimeDir(t)
	nameless := layout.Socket("herrscher-command-")
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "unix", nameless)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { obs.LogCleanup(listener.Close()) })
	dialed := make(chan struct{}, 1)
	go func() {
		if conn, acceptErr := listener.Accept(); acceptErr == nil {
			dialed <- struct{}{}
			obs.LogCleanup(conn.Close())
		}
	}()
	_, handled, err := ForwardToDaemon(t.Context(), clitext.NewMessages(), layout, filepath.Join(t.TempDir(), "absent.json"), "", []string{"session", "list"})
	if handled || err != nil {
		t.Fatalf("ForwardToDaemon = handled %v, %v, want no daemon reached", handled, err)
	}
	if _, err := DaemonDispatch(t.Context(), clitext.NewMessages(), layout, "", []string{"session", "list"}); !IsDaemonNotRunning(err) {
		t.Fatalf("DaemonDispatch = %v, want no daemon running", err)
	}
	select {
	case <-dialed:
		t.Fatal("a client without an instance id dialed the socket of an empty id")
	default:
	}
}
