package host

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/daemonsocket"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

var errTerminalAccept = errors.New("accept: the listener failed for good")

type brokenListener struct{}

func (brokenListener) Accept() (net.Conn, error) { return nil, errTerminalAccept }

func (brokenListener) Close() error { return nil }

func (brokenListener) Addr() net.Addr { return nil }

func listenBroken(context.Context, string) (net.Listener, error) { return brokenListener{}, nil }

func openerHub(t *testing.T, adjustments ...func(*hubNeeds)) *hub {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	h := newHub(adjusted(hubNeeds{store: st, bridges: &stubBridges{}, partDir: t.TempDir(), approvals: testApprovals(t), sessions: idleTable(), writes: config.PluginWritesAllow, runtime: isolatedRuntimeDir(t)}, adjustments))
	t.Cleanup(h.presence.StopLive)
	return h
}

func openedAs(name, incarnation string) state.Session {
	return state.Session{Person: authz.LocalPersonID, Name: name, Incarnation: incarnation}
}

func requireControlAnswers(t *testing.T, h *hub, name string) {
	t.Helper()
	conn, err := control.Dial(control.SocketPath(h.rooms.runtime, h.rooms.instanceID, name))
	if err != nil {
		t.Fatalf("the control socket of %s does not answer: %v", name, err)
	}
	obs.LogCleanup(conn.Close())
}

func TestASessionWhoseControlSocketBreaksEndsWithItsCause(t *testing.T) {
	h := openerHub(t, func(needs *hubNeeds) { needs.listen = listenBroken })
	ctx, cancel := context.WithCancel(t.Context())
	room, err := h.rooms.open(ctx, openedAs("broken-"+turn.NewID(), "only"))
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		room.Close()
	})
	var ran error
	warntest.Await(t, warntest.Background(func() { ran = room.Run(ctx) }), "the session outlived its control socket")
	if !errors.Is(ran, errTerminalAccept) {
		t.Fatalf("Run = %v, want the failure of the control socket", ran)
	}
}

func TestASessionThatIsEndedReportsNoCause(t *testing.T) {
	h := openerHub(t)
	ctx, cancel := context.WithCancel(t.Context())
	room, err := h.rooms.open(ctx, openedAs("ended-"+turn.NewID(), "only"))
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	var ran error
	ended := warntest.Background(func() { ran = room.Run(ctx) })
	cancel()
	room.Close()
	warntest.Await(t, ended, "the session outlived its end")
	if ran != nil {
		t.Fatalf("Run = %v once the session was ended, want no cause", ran)
	}
}

func TestClosingASessionWaitsForItsCommandListenerToStop(t *testing.T) {
	listener, err := control.Listen(t.Context(), tmpSock(t))
	if err != nil {
		t.Fatal(err)
	}
	acceptor := control.Serve(t.Context(), listener)
	stopped := make(chan struct{})
	commands := closedMark{closed: make(chan struct{})}
	room := sessionRoom{acceptor: acceptor, commands: commands, serving: daemonsocket.Serving{Stopped: stopped}}
	released := warntest.Background(room.Close)
	warntest.Await(t, commands.closed, "the command listener was never closed")
	select {
	case <-released:
		t.Fatal("the close returned while the command listener was still closing")
	default:
	}
	close(stopped)
	warntest.Await(t, released, "the close never returned after the command listener stopped")
}

type closedMark struct{ closed chan struct{} }

func (c closedMark) Close() error {
	close(c.closed)
	return nil
}

func TestASessionComesBackOnItsNameAfterItsEnd(t *testing.T) {
	h := openerHub(t)
	name := "rebind-" + turn.NewID()
	first := occupyRoom(t, h, openedAs(name, "old-incarnation"))
	awaitRegisteredIncarnation(t, h.sessions, name, "old-incarnation")
	first.release()

	occupyRoom(t, h, openedAs(name, "new-incarnation"))
	awaitRegisteredIncarnation(t, h.sessions, name, "new-incarnation")
	warntest.Await(t, first.room.Released(), "the released command socket never finished its join")
	requireControlAnswers(t, h, name)
	if !isServed(t, h, name) {
		t.Fatal("the restarted command socket disappeared when the released one finished")
	}
}

func TestTheSocketsOfASessionOutliveTheContextThatOpenedIt(t *testing.T) {
	h := openerHub(t)
	name := "outlive-" + turn.NewID()
	if err := h.st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1"}, nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	h.presence.Reconcile(ctx)
	cancel()
	<-time.After(200 * time.Millisecond)
	requireControlAnswers(t, h, name)
}

func TestASessionComesBackWhileItsFormerTeardownIsStuck(t *testing.T) {
	h := openerHub(t)
	name := "overrun-" + turn.NewID()
	first := occupyRoom(t, h, openedAs(name, "old-incarnation"))
	awaitRegisteredIncarnation(t, h.sessions, name, "old-incarnation")
	releaseTeardown := sync.OnceFunc(h.sessions.mu.Unlock)
	h.sessions.mu.Lock()
	t.Cleanup(releaseTeardown)

	warntest.Await(t, warntest.Background(first.release), "the sockets waited for the stuck teardown")
	if isServed(t, h, name) {
		t.Fatal("the command socket still answers once the session is closed")
	}
	occupyRoom(t, h, openedAs(name, "new-incarnation"))
	releaseTeardown()
	warntest.Await(t, first.ended, "the former session never ended")
	requireControlAnswers(t, h, name)
}

func TestTheCommandSocketOfAClosedSessionIsUnreachable(t *testing.T) {
	h := openerHub(t)
	for range 3000 {
		name := "released-" + turn.NewID()
		ctx, cancel := context.WithCancel(t.Context())
		room, err := h.rooms.open(ctx, openedAs(name, "incarnation"))
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		room.Close()
		if socketAnswers(t, h.rooms.runtime, daemonlink.SessionCommandPath(h.rooms.runtime, h.rooms.instanceID, name)) {
			t.Fatalf("session %s: the command socket still answers once closed", name)
		}
	}
}
