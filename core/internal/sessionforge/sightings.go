package sessionforge

import (
	"sync"
	"time"

	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/prwatch"
)

const sightingAge = 30 * time.Second

type sightings struct {
	mu     sync.Mutex
	clock  prwatch.Clock
	byName map[string]sighting
}

type sighting struct {
	pull forge.PullRequest
	seen time.Time
}

func newSightings(clock prwatch.Clock) *sightings {
	return &sightings{clock: clock, byName: make(map[string]sighting)}
}

func (s *sightings) remember(name string, pull forge.PullRequest, seen time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropExpiredLocked(s.clock.Now())
	s.byName[name] = sighting{pull: pull, seen: seen}
}

func (s *sightings) fresh(name string, ref forge.PullRequestRef) (forge.PullRequest, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now()
	last, ok := s.byName[name]
	if !ok {
		return forge.PullRequest{}, false
	}
	if now.Sub(last.seen) > sightingAge {
		delete(s.byName, name)
		return forge.PullRequest{}, false
	}
	if last.pull.Ref != ref {
		return forge.PullRequest{}, false
	}
	return last.pull, true
}

func (s *sightings) dropExpiredLocked(now time.Time) {
	for name := range s.byName {
		if now.Sub(s.byName[name].seen) > sightingAge {
			delete(s.byName, name)
		}
	}
}
