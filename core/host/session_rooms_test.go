package host

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/presence"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func holdDispatch(t *testing.T, h *hub) func() {
	t.Helper()
	held, free := make(chan struct{}), make(chan struct{})
	ended := warntest.Background(func() {
		obs.LogCleanup(h.presence.Reconciling(t.Context(), func(context.Context) error {
			close(held)
			<-free
			return nil
		}))
	})
	warntest.Await(t, held, "the long command never started")
	release := sync.OnceFunc(func() {
		close(free)
		warntest.Await(t, ended, "the long command never ended")
	})
	t.Cleanup(release)
	return release
}

func requireDispatchFree(t *testing.T, h *hub, held string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := h.presence.Reconciling(ctx, func(context.Context) error { return nil }); err != nil {
		t.Fatalf("%s: %v", held, err)
	}
}

type occupiedRoom struct {
	cancel context.CancelFunc
	room   presence.Room
	ended  <-chan struct{}
}

func occupyRoom(t *testing.T, h *hub, sess state.Session) occupiedRoom {
	t.Helper()
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	room, err := h.openSession(ctx, sess)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	occupied := occupiedRoom{cancel: cancel, room: room, ended: warntest.Background(func() { obs.LogCleanup(room.Run(ctx)) })}
	t.Cleanup(func() { occupied.leave(t) })
	return occupied
}

func (o occupiedRoom) release() {
	o.cancel()
	o.room.Close()
}

func (o occupiedRoom) leave(t *testing.T) {
	t.Helper()
	o.release()
	warntest.Await(t, o.ended, "the session never ended")
	warntest.Await(t, o.room.Released(), "the commands of the session were never released")
}

func isServed(t *testing.T, h *hub, session string) bool {
	t.Helper()
	return socketAnswers(t, h.runtime, daemonlink.SessionCommandPath(h.runtime, h.instanceID, session))
}
