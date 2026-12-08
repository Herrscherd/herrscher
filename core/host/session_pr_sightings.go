package host

import (
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const sessionPRObservationAge = 30 * time.Second

type prSightings struct {
	mu     sync.Mutex
	maxAge time.Duration
	byName map[string]prSighting
}

type prSighting struct {
	pull contracts.PullRequest
	at   time.Time
}

func newPRSightings(maxAge time.Duration) *prSightings {
	return &prSightings{maxAge: maxAge, byName: make(map[string]prSighting)}
}

func (s *prSightings) remember(name string, pull contracts.PullRequest) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byName[name] = prSighting{pull: pull, at: time.Now()}
}

func (s *prSightings) fresh(name string, ref contracts.PullRequestRef) (contracts.PullRequest, bool) {
	if s == nil {
		return contracts.PullRequest{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sighting, ok := s.byName[name]
	if !ok || sighting.pull.Ref != ref || time.Since(sighting.at) >= s.maxAge {
		return contracts.PullRequest{}, false
	}
	return sighting.pull, true
}
