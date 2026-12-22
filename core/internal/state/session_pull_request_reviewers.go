package state

import (
	"fmt"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type PullRequestReviewer struct {
	Account string                  `json:"account"`
	State   contracts.ReviewerState `json:"state"`
}

type PullRequestReviewers struct {
	Revision  contracts.Revision    `json:"revision,omitempty"`
	Known     bool                  `json:"known,omitempty"`
	Reviewers []PullRequestReviewer `json:"reviewers,omitempty"`
}

func (r PullRequestReviewers) CurrentFor(revision contracts.Revision) bool {
	return r.Known && r.Revision == revision
}

func (r PullRequestReviewers) ChangesRequested() bool {
	return slices.ContainsFunc(r.Reviewers, func(reviewer PullRequestReviewer) bool {
		return reviewer.State == contracts.ReviewerChangesRequested
	})
}

func (r PullRequestReviewers) equal(other PullRequestReviewers) bool {
	return r.Revision == other.Revision && r.Known == other.Known && slices.Equal(r.Reviewers, other.Reviewers)
}

func (s *State) RecordPullRequestReviewers(name string, reviewers PullRequestReviewers) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return fmt.Errorf("%w: %q", errNoSession, name)
	}
	previous := s.Sessions[idx].PullRequestReviewers
	if previous.equal(reviewers) {
		return nil
	}
	s.Sessions[idx].PullRequestReviewers = reviewers
	if err := s.saveLocked(); err != nil {
		s.Sessions[idx].PullRequestReviewers = previous
		return err
	}
	return nil
}
