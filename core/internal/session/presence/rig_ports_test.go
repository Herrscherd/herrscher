package presence

import (
	"context"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

type testRoom struct {
	unreachable chan error
	stay        <-chan struct{}
	lingers     time.Duration
	answering   bool
	onClose     func()

	shut     sync.Once
	closed   chan struct{}
	released chan struct{}
	left     chan struct{}
}

func newRoom() *testRoom {
	return &testRoom{
		unreachable: make(chan error, 1),
		stay:        closedSignal(),
		onClose:     func() {},
		closed:      make(chan struct{}),
		released:    make(chan struct{}),
		left:        make(chan struct{}),
	}
}

func unreachableRoom(cause error) *testRoom {
	room := newRoom()
	room.unreachable <- cause
	return room
}

func lingeringRoom(lingers time.Duration) *testRoom {
	room := newRoom()
	room.lingers = lingers
	return room
}

func heldRoom(stay <-chan struct{}) *testRoom {
	room := newRoom()
	room.stay = stay
	return room
}

func (r *testRoom) Run(ctx context.Context) error {
	defer close(r.left)
	select {
	case cause := <-r.unreachable:
		return cause
	case <-ctx.Done():
	}
	time.Sleep(r.lingers)
	<-r.stay
	return nil
}

func (r *testRoom) Close() {
	r.onClose()
	r.shut.Do(func() {
		close(r.closed)
		if !r.answering {
			close(r.released)
		}
	})
}

func (r *testRoom) Released() <-chan struct{} { return r.released }

type bridgeStub struct {
	start    func(session supervisor.Session, grace time.Duration) error
	restart  func(session supervisor.Session, grace time.Duration) error
	stop     func(name string) error
	stopping func(name string) <-chan struct{}

	started   calls
	restarted calls
	stopped   calls
}

func (b *bridgeStub) StartWithin(session supervisor.Session, grace time.Duration) error {
	b.started.add(session.Name)
	if b.start == nil {
		return nil
	}
	return b.start(session, grace)
}

func (b *bridgeStub) RestartWithin(session supervisor.Session, grace time.Duration) error {
	b.restarted.add(session.Name)
	if b.restart == nil {
		return nil
	}
	return b.restart(session, grace)
}

func (b *bridgeStub) Stop(name string) error {
	b.stopped.add(name)
	if b.stop == nil {
		return nil
	}
	return b.stop(name)
}

func (b *bridgeStub) Stopping(name string) <-chan struct{} {
	if b.stopping == nil {
		return nil
	}
	return b.stopping(name)
}

type farewell struct{ session, renamedTo string }

type followers struct {
	forgotten calls
	held      calls
	unheld    calls
	sealed    calls
	unsealed  calls

	mu     sync.Mutex
	closed []farewell
	keeps  func(session string) bool
}

func (f *followers) HoldPushes(session string) func() {
	f.held.add(session)
	return func() { f.unheld.add(session) }
}

func (f *followers) SealBacklog(session string) func() {
	f.sealed.add(session)
	return func() { f.unsealed.add(session) }
}

func (f *followers) Forget(session string) { f.forgotten.add(session) }

func (f *followers) Closed(session, renamedTo string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, farewell{session: session, renamedTo: renamedTo})
}

func (f *followers) KeepTokens(live func(string) bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keeps = live
}
