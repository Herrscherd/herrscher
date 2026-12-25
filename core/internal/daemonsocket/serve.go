package daemonsocket

import (
	"context"
	"net"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/openconn"
)

// Serving follows the end of a Serve: Stopped closes once no new connection is accepted, and Released once every command
// has returned or JoinBudget is spent.
type Serving struct {
	Stopped  <-chan struct{}
	Released <-chan struct{}
}

// Serve answers every connection of listener until ctx ends, then closes listener and gives the running commands
// JoinBudget to return. Past it, it closes their connections and calls OnOverrun.
func (s *Server) Serve(ctx context.Context, listener net.Listener) Serving {
	stopped := make(chan struct{})
	released := make(chan struct{})
	accepting := make(chan struct{})
	var running handlers
	conns := openconn.NewSet()
	go func() {
		defer close(accepting)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conns.Add(conn)
			running.add()
			go func() {
				defer running.done()
				defer conns.Remove(conn)
				s.Answer(ctx, conn)
			}()
		}
	}()
	go func() {
		<-ctx.Done()
		obs.CloseRead(listener)
		<-accepting
		close(stopped)
		if !running.joinWithin(s.JoinBudget) {
			conns.CloseAll()
			s.OnOverrun(s.JoinBudget)
		}
		close(released)
	}()
	return Serving{Stopped: stopped, Released: released}
}

type handlers struct {
	mu     sync.Mutex
	active int
	idle   chan struct{}
}

func (h *handlers) add() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.active == 0 {
		h.idle = make(chan struct{})
	}
	h.active++
}

func (h *handlers) done() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.active--
	if h.active == 0 {
		close(h.idle)
	}
}

func (h *handlers) joinWithin(budget time.Duration) bool {
	h.mu.Lock()
	if h.active == 0 {
		h.mu.Unlock()
		return true
	}
	idle := h.idle
	h.mu.Unlock()
	timer := time.NewTimer(budget)
	defer timer.Stop()
	select {
	case <-idle:
		return true
	case <-timer.C:
		return false
	}
}
