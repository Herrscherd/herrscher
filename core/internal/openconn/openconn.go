// Package openconn ends network connections when the work that holds them ends.
package openconn

import (
	"context"
	"net"
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/obs"
)

// Set holds the connections a listener is serving, so that they can all be closed when it stops.
type Set struct {
	mu    sync.Mutex
	conns map[net.Conn]struct{}
}

// NewSet returns an empty set.
func NewSet() *Set {
	return &Set{conns: make(map[net.Conn]struct{})}
}

// Add records a connection that is being served.
func (s *Set) Add(conn net.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conns[conn] = struct{}{}
}

// Remove forgets a connection that is no longer served.
func (s *Set) Remove(conn net.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.conns, conn)
}

// CloseAll closes every connection still in the set.
func (s *Set) CloseAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for conn := range s.conns {
		obs.CloseRead(conn)
	}
}

// CloseOnDone closes conn when ctx ends. The returned function cancels that, and waits for a close already started.
func CloseOnDone(ctx context.Context, conn net.Conn) func() {
	closed := make(chan struct{})
	stopAfter := context.AfterFunc(ctx, func() {
		defer close(closed)
		obs.LogCleanup(conn.Close())
	})
	return func() {
		if !stopAfter() {
			<-closed
		}
	}
}
