package state

import (
	"fmt"

	"github.com/Herrscherd/herrscher/core/internal/forge"
)

// RecordPullRequestReviewers stores the reviewer snapshot of a session and saves the state.
func (s *State) RecordPullRequestReviewers(name string, reviewers forge.PullRequestReviewers) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return fmt.Errorf("%w: %q", errNoSession, name)
	}
	previous := s.Sessions[idx].PullRequestReviewers
	if previous.Equal(reviewers) {
		return nil
	}
	s.Sessions[idx].PullRequestReviewers = reviewers
	if err := s.saveLocked(); err != nil {
		s.Sessions[idx].PullRequestReviewers = previous
		return err
	}
	return nil
}
