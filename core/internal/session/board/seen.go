package board

import (
	"sync"
	"time"
)

// Seen remembers when a person last looked at each session. What finished before it was created counts as seen.
type Seen struct {
	clock func() time.Time
	floor time.Time

	mu    sync.Mutex
	marks map[string]time.Time
}

// NewSeen returns a Seen that reads the time from clock.
func NewSeen(clock func() time.Time) *Seen {
	return &Seen{clock: clock, floor: clock(), marks: make(map[string]time.Time)}
}

// Mark records that a person looks at the session called name now.
func (s *Seen) Mark(name string) {
	now := s.clock()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.marks[name] = now
}

// Since returns when a person last looked at the session called name.
func (s *Seen) Since(name string) time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if seen, marked := s.marks[name]; marked {
		return seen
	}
	return s.floor
}
