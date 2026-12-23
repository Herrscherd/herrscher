package state

import (
	"fmt"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// PullRequestReviewer is one reviewer of the session's pull request and the state of their review.
type PullRequestReviewer struct {
	Account string                  `json:"account"`
	State   contracts.ReviewerState `json:"state"`
	Stale   bool                    `json:"stale,omitempty"`
}

// PullRequestReviewers is the reviewer snapshot of a pull request at one revision.
type PullRequestReviewers struct {
	Revision  contracts.Revision    `json:"revision,omitempty"`
	Known     bool                  `json:"known,omitempty"`
	Reviewers []PullRequestReviewer `json:"reviewers,omitempty"`
}

// CurrentFor reports whether the snapshot was read for the given revision.
func (r PullRequestReviewers) CurrentFor(revision contracts.Revision) bool {
	return r.Known && r.Revision == revision
}

// StaleApprovalOnly reports whether reviewers approved, and every approval is on an older commit than the head.
func (r PullRequestReviewers) StaleApprovalOnly() bool {
	stale := false
	for _, reviewer := range r.Reviewers {
		if reviewer.State != contracts.ReviewerApproved {
			continue
		}
		if !reviewer.Stale {
			return false
		}
		stale = true
	}
	return stale
}

// ChangesRequested reports whether a reviewer asked for changes.
func (r PullRequestReviewers) ChangesRequested() bool {
	return slices.ContainsFunc(r.Reviewers, func(reviewer PullRequestReviewer) bool {
		return reviewer.State == contracts.ReviewerChangesRequested
	})
}

func (r PullRequestReviewers) equal(other PullRequestReviewers) bool {
	return r.Revision == other.Revision && r.Known == other.Known && slices.Equal(r.Reviewers, other.Reviewers)
}

// RecordPullRequestReviewers stores the reviewer snapshot of a session and saves the state.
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
