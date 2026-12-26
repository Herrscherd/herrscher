package state

import (
	"fmt"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/forge"
)

// SetSessionLiveness tells the state whether a session's run loop is held by this daemon, so a killed reviewer is seen as gone.
func (s *State) SetSessionLiveness(live func(name string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessionLive = live
}

func (s *State) reviewerLive(name string) bool {
	s.mu.Lock()
	live := s.sessionLive
	s.mu.Unlock()
	return live == nil || live(name)
}

// SettleAgentReview returns the review as it stands now that its reviewer may be gone.
func (s *State) SettleAgentReview(review *forge.AgentReview) *forge.AgentReview {
	if !review.Running() {
		return review
	}
	reviewer, ok := s.FindSession(review.Session)
	if !ok {
		return review.Settled(forge.Reviewer{})
	}
	return review.Settled(forge.Reviewer{
		Session:     reviewer.Name,
		Incarnation: reviewer.Incarnation,
		Archived:    reviewer.Archived,
		Live:        s.reviewerLive(reviewer.Name),
	})
}

// SetAgentReview stores review as the agent review of the session name, replacing the last one.
func (s *State) SetAgentReview(name string, review *forge.AgentReview) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return fmt.Errorf("%w: %q", errNoSession, name)
	}
	previous := s.Sessions[idx].AgentReview
	s.Sessions[idx].AgentReview = review
	if err := s.saveLocked(); err != nil {
		s.Sessions[idx].AgentReview = previous
		return err
	}
	return nil
}

// FinishAgentReview records a verdict once, from the reviewer of the running review on its commit.
func (s *State) FinishAgentReview(name, reviewer, incarnation, commit string, verdict forge.AgentReviewState, summary string, axes []forge.AxisRemarks, decidedAt time.Time) (bool, error) {
	if !verdict.Decides() {
		return false, fmt.Errorf("%w: %s", forge.ErrAgentReviewState, verdict)
	}
	var previous *forge.AgentReview
	holds := func(session *Session) bool {
		review := session.AgentReview
		if !review.RunningBy(reviewer, incarnation) || !review.RunningOn(commit) {
			return false
		}
		previous = review
		return true
	}
	next := func(session *Session) {
		session.AgentReview = session.AgentReview.Decided(verdict, summary, axes, decidedAt)
	}
	restore := func(session *Session) { session.AgentReview = previous }
	return s.compareAndSetSession(name, holds, next, restore)
}

// FailAgentReviewBy marks the running review given to that incarnation of the reviewer as failed, once its turn has ended without a verdict.
func (s *State) FailAgentReviewBy(reviewer, incarnation string) (bool, error) {
	return s.failRunningAgentReviews(func(review *forge.AgentReview) bool {
		return review.RunningBy(reviewer, incarnation)
	})
}

// FailRunningAgentReviews marks every running review as failed, since no reviewer turn survives a restart of the daemon.
func (s *State) FailRunningAgentReviews() (bool, error) {
	return s.failRunningAgentReviews((*forge.AgentReview).Running)
}

func (s *State) failRunningAgentReviews(concerned func(*forge.AgentReview) bool) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := make(map[int]*forge.AgentReview)
	for idx := range s.Sessions {
		review := s.Sessions[idx].AgentReview
		if !concerned(review) {
			continue
		}
		previous[idx] = review
		s.Sessions[idx].AgentReview = review.Failed()
	}
	if len(previous) == 0 {
		return false, nil
	}
	if err := s.saveLocked(); err != nil {
		for idx, review := range previous {
			s.Sessions[idx].AgentReview = review
		}
		return false, err
	}
	return true, nil
}

// FailAgentReviewOf marks the review as failed when it is still the running review that its reviewer started on that commit, so a verdict already recorded is never overwritten.
func (s *State) FailAgentReviewOf(name string, started forge.AgentReview) (bool, error) {
	var previous *forge.AgentReview
	holds := func(session *Session) bool {
		current := session.AgentReview
		if !current.RunningBy(started.Session, started.Incarnation) || !current.RunningOn(started.Commit) {
			return false
		}
		previous = current
		return true
	}
	next := func(session *Session) { session.AgentReview = session.AgentReview.Failed() }
	restore := func(session *Session) { session.AgentReview = previous }
	return s.compareAndSetSession(name, holds, next, restore)
}
