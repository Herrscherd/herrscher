package turn

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

type slot struct {
	taken   chan struct{}
	running atomic.Bool

	mu     sync.Mutex
	opened time.Time
}

func newSlot() *slot {
	return &slot{taken: make(chan struct{}, 1)}
}

func (s *slot) enter(ctx context.Context) bool {
	select {
	case s.taken <- struct{}{}:
		s.running.Store(true)
		return true
	case <-ctx.Done():
		return false
	}
}

func (s *slot) leave() {
	s.running.Store(false)
	<-s.taken
}

func (s *slot) claim() (func(), bool) {
	select {
	case s.taken <- struct{}{}:
		return func() { <-s.taken }, true
	default:
		return nil, false
	}
}

func (s *slot) awaitFree(ctx context.Context) {
	select {
	case s.taken <- struct{}{}:
		<-s.taken
	case <-ctx.Done():
	}
}

func (s *slot) working() bool {
	return s.running.Load()
}

func (s *slot) open(since time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opened = since
}

func (s *slot) close() {
	s.open(time.Time{})
}

func (s *slot) openedAt() (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.opened, !s.opened.IsZero()
}
