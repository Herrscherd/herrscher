package state

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// AgentReviewState is where an agent review of a pull request stands.
type AgentReviewState uint8

// The four states of an agent review.
const (
	AgentReviewRunning AgentReviewState = iota + 1
	AgentReviewApproved
	AgentReviewChanges
	AgentReviewFailed
)

// ErrAgentReviewState reports a state that is none of the four agent review states.
var ErrAgentReviewState = errors.New("unknown agent review state")

// MarshalText writes the wire word of the state and refuses a state that is none of the four.
func (s AgentReviewState) MarshalText() ([]byte, error) {
	word, ok := s.word()
	if !ok {
		return nil, fmt.Errorf("%w: %d", ErrAgentReviewState, uint8(s))
	}
	return []byte(word), nil
}

// UnmarshalText reads the wire word of a state and refuses any other word.
func (s *AgentReviewState) UnmarshalText(text []byte) error {
	for _, candidate := range []AgentReviewState{AgentReviewRunning, AgentReviewApproved, AgentReviewChanges, AgentReviewFailed} {
		if word, _ := candidate.word(); word == string(text) {
			*s = candidate
			return nil
		}
	}
	return fmt.Errorf("%w: %q", ErrAgentReviewState, text)
}

// String returns the wire word of the state.
func (s AgentReviewState) String() string {
	if word, ok := s.word(); ok {
		return word
	}
	return "unknown"
}

func (s AgentReviewState) word() (string, bool) {
	switch s {
	case AgentReviewRunning:
		return "running", true
	case AgentReviewApproved:
		return "approved", true
	case AgentReviewChanges:
		return "changes", true
	case AgentReviewFailed:
		return "failed", true
	}
	return "", false
}

// AgentReview is the review an agent made of a session's pull request at one commit.
type AgentReview struct {
	PullRequest int              `json:"pullRequest"`
	Session     string           `json:"session"`
	Incarnation string           `json:"incarnation"`
	Agent       string           `json:"agent"`
	Commit      string           `json:"commit"`
	State       AgentReviewState `json:"state"`
	Summary     string           `json:"summary,omitempty"`
	At          time.Time        `json:"at"`
}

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

// SettleAgentReview returns the review as it stands now, a running review whose reviewer is gone or killed becoming failed.
func (s *State) SettleAgentReview(review *AgentReview) *AgentReview {
	if review == nil || review.State != AgentReviewRunning {
		return review
	}
	reviewer, ok := s.FindSession(review.Session)
	if ok && !reviewer.Archived && reviewer.Incarnation == review.Incarnation && s.reviewerLive(review.Session) {
		return review
	}
	settled := *review
	settled.State = AgentReviewFailed
	return &settled
}

// SetAgentReview stores review as the agent review of the session name, replacing the last one.
func (s *State) SetAgentReview(name string, review *AgentReview) error {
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
func (s *State) FinishAgentReview(name, reviewer, incarnation, commit string, verdict AgentReviewState, summary string, decidedAt time.Time) (bool, error) {
	if verdict != AgentReviewApproved && verdict != AgentReviewChanges {
		return false, fmt.Errorf("%w: %s", ErrAgentReviewState, verdict)
	}
	var previous *AgentReview
	holds := func(session *Session) bool {
		review := session.AgentReview
		if review == nil || review.State != AgentReviewRunning || review.Session != reviewer || review.Incarnation != incarnation || review.Commit != commit {
			return false
		}
		previous = review
		return true
	}
	next := func(session *Session) {
		finished := *session.AgentReview
		finished.State = verdict
		finished.Summary = summary
		finished.At = decidedAt
		session.AgentReview = &finished
	}
	restore := func(session *Session) { session.AgentReview = previous }
	return s.compareAndSetSession(name, holds, next, restore)
}

// FailAgentReviewBy marks the running review that reviewer was given as failed, once the reviewer's turn has ended without a verdict.
func (s *State) FailAgentReviewBy(reviewer string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		review := s.Sessions[idx].AgentReview
		if review == nil || review.State != AgentReviewRunning || review.Session != reviewer {
			continue
		}
		failed := *review
		failed.State = AgentReviewFailed
		s.Sessions[idx].AgentReview = &failed
		if err := s.saveLocked(); err != nil {
			s.Sessions[idx].AgentReview = review
			return false, err
		}
		return true, nil
	}
	return false, nil
}

// FailAgentReviewOf marks the review as failed when it is still the running review that its reviewer started on that commit, so a verdict already recorded is never overwritten.
func (s *State) FailAgentReviewOf(name string, started AgentReview) (bool, error) {
	var previous *AgentReview
	holds := func(session *Session) bool {
		current := session.AgentReview
		if current == nil || current.State != AgentReviewRunning || current.Session != started.Session || current.Incarnation != started.Incarnation || current.Commit != started.Commit {
			return false
		}
		previous = current
		return true
	}
	next := func(session *Session) {
		failed := *session.AgentReview
		failed.State = AgentReviewFailed
		session.AgentReview = &failed
	}
	restore := func(session *Session) { session.AgentReview = previous }
	return s.compareAndSetSession(name, holds, next, restore)
}

// RunningAgentReviewers lists the reviewers that hold a running agent review, once each.
func (s *State) RunningAgentReviewers() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var reviewers []string
	for idx := range s.Sessions {
		review := s.Sessions[idx].AgentReview
		if review != nil && review.State == AgentReviewRunning && !slices.Contains(reviewers, review.Session) {
			reviewers = append(reviewers, review.Session)
		}
	}
	return reviewers
}
