package forge

import (
	"errors"
	"fmt"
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
