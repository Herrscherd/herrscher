package host

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func addRefusalSession(t *testing.T, h *hub, name string) {
	t.Helper()
	if err := h.st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1", Incarnation: name}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestRefusedStartCreatesNoSocketAndStartsNoLoop(t *testing.T) {
	h := newTestHub(t)
	name := "refused-start-" + turn.NewID()
	addRefusalSession(t, h, name)
	never := make(chan struct{})
	t.Cleanup(func() { close(never) })
	h.stopping = func(string) <-chan struct{} { return never }
	var listened, started atomic.Int32
	listen := h.listen
	h.listen = func(ctx context.Context, path string) (net.Listener, error) {
		listened.Add(1)
		return listen(ctx, path)
	}
	h.startBridge = func(state.Session, time.Duration) error {
		started.Add(1)
		return nil
	}
	sess, _ := h.st.FindSession(name)

	_, err := h.goLiveAndPersist(t.Context(), sess, func() error { return nil })
	if !errors.Is(err, supervisor.ErrStillStopping) {
		t.Fatalf("goLiveAndPersist = %v, want ErrStillStopping", err)
	}
	if n := listened.Load(); n != 0 {
		t.Fatalf("a refused start opened %d control socket(s), want none", n)
	}
	if n := started.Load(); n != 0 {
		t.Fatalf("a refused start launched %d bridge(s), want none", n)
	}
	if _, statErr := os.Stat(control.SocketPath(h.runtime, h.instanceID, name)); !os.IsNotExist(statErr) {
		t.Fatalf("a refused start left a control socket behind: %v", statErr)
	}
	if h.isLive(name) {
		t.Fatal("a refused start marked the session live")
	}
}

func TestRefusedSessionJournalsOnlyItsTransitions(t *testing.T) {
	var out bytes.Buffer
	h := newTestHub(t, withWarnings(&out))
	name := "journal-" + turn.NewID()
	addRefusalSession(t, h, name)
	var refusing atomic.Bool
	refusing.Store(true)
	h.startBridge = func(state.Session, time.Duration) error {
		if refusing.Load() {
			return supervisor.ErrStillStopping
		}
		return nil
	}

	for range 3 {
		h.reconcile(t.Context())
	}
	if n := strings.Count(out.String(), `"`+name+`"`); n != 1 {
		t.Fatalf("three refused commands printed %d lines for the session, want 1:\n%s", n, out.String())
	}

	refusing.Store(false)
	h.reconcile(t.Context())
	h.reconcile(t.Context())
	if n := strings.Count(out.String(), `"`+name+`"`); n != 2 {
		t.Fatalf("recovery and the commands after it printed %d lines for the session, want 2 (refusal then recovery):\n%s", n, out.String())
	}
	if !h.isLive(name) {
		t.Fatal("the session did not come live once its start stopped being refused")
	}
}

func TestRefusedSessionComesLiveWhenItsOldBridgeSettles(t *testing.T) {
	h := newTestHub(t)
	name := "relaunch-" + turn.NewID()
	addRefusalSession(t, h, name)
	settled := make(chan struct{})
	var stillStopping atomic.Bool
	stillStopping.Store(true)
	h.stopping = func(string) <-chan struct{} {
		if stillStopping.Load() {
			return settled
		}
		return nil
	}
	h.startBridge = func(state.Session, time.Duration) error { return nil }

	h.reconcile(t.Context())
	if h.isLive(name) {
		t.Fatal("the session went live while its old bridge was still stopping")
	}

	stillStopping.Store(false)
	close(settled)
	awaitClosed(t, h.relaunches.Settled(), "the relaunch of the refused session never finished")
	if !h.isLive(name) {
		t.Fatal("the refused session did not come live after its old bridge settled, and no command was sent")
	}
}

func TestRefusedSessionIsNotRelaunchedAfterTheHubCloses(t *testing.T) {
	h := newTestHub(t)
	name := "closed-" + turn.NewID()
	addRefusalSession(t, h, name)
	settled := make(chan struct{})
	var stillStopping atomic.Bool
	stillStopping.Store(true)
	h.stopping = func(string) <-chan struct{} {
		if stillStopping.Load() {
			return settled
		}
		return nil
	}
	var listened atomic.Int32
	listen := h.listen
	h.listen = func(ctx context.Context, path string) (net.Listener, error) {
		listened.Add(1)
		return listen(ctx, path)
	}
	h.startBridge = func(state.Session, time.Duration) error { return nil }

	h.reconcile(t.Context())
	h.stopLive()
	stillStopping.Store(false)
	close(settled)
	awaitClosed(t, h.relaunches.Settled(), "the relaunch of the refused session never finished")

	if h.isLive(name) {
		t.Fatal("a hub closed while the session was refused relaunched it")
	}
	if n := listened.Load(); n != 0 {
		t.Fatalf("a closed hub opened %d control socket(s) for a refused session, want none", n)
	}
}
