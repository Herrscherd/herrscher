package host

import (
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const sessionPRObservationAge = 30 * time.Second

type prSightings struct {
	mu     sync.Mutex
	now    func() time.Time
	byName map[string]prSighting
}

type prSighting struct {
	pull contracts.PullRequest
	seen time.Time
}

func newPRSightings() *prSightings {
	return &prSightings{now: time.Now, byName: make(map[string]prSighting)}
}

func (s *prSightings) remember(name string, pull contracts.PullRequest, seen time.Time) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropExpiredLocked(s.now())
	s.byName[name] = prSighting{pull: pull, seen: seen}
}

func (s *prSightings) fresh(name string, ref contracts.PullRequestRef) (contracts.PullRequest, bool) {
	if s == nil {
		return contracts.PullRequest{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	sighting, ok := s.byName[name]
	if !ok {
		return contracts.PullRequest{}, false
	}
	if now.Sub(sighting.seen) >= sessionPRObservationAge {
		delete(s.byName, name)
		return contracts.PullRequest{}, false
	}
	if sighting.pull.Ref != ref {
		return contracts.PullRequest{}, false
	}
	return sighting.pull, true
}

func (s *prSightings) dropExpiredLocked(now time.Time) {
	for name := range s.byName {
		if now.Sub(s.byName[name].seen) >= sessionPRObservationAge {
			delete(s.byName, name)
		}
	}
}
