package turn

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/timeline"
)

type slot struct {
	taken   chan struct{}
	running atomic.Bool

	mu       sync.Mutex
	opened   time.Time
	activity string
	last     time.Duration
	measured bool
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
	s.activity = ""
}

func (s *slot) close(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.opened.IsZero() {
		s.last, s.measured = now.Sub(s.opened), true
	}
	s.opened = time.Time{}
	s.activity = ""
}

func (s *slot) lastTurn() (time.Duration, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last, s.measured
}

func (s *slot) openedAt() (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.opened, !s.opened.IsZero()
}

func (s *slot) note(event contracts.Event) {
	if event.T != eventwire.EventThinking && event.T != eventwire.EventStatus {
		return
	}
	text := timeline.BoundField(strings.TrimSpace(event.Text))
	if text == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.opened.IsZero() {
		s.activity = text
	}
}

func (s *slot) lastActivity() (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activity, s.activity != ""
}
