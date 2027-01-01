package forge

import (
	"fmt"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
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
var ErrAgentReviewState = localized.NewSentinel(clitext.StateFaultAgentReviewState, "unknown agent review state")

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

// Decides reports whether the state is the verdict of a reviewer.
func (s AgentReviewState) Decides() bool {
	return s == AgentReviewApproved || s == AgentReviewChanges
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
	Axes        []AxisRemarks    `json:"axes,omitempty"`
	At          time.Time        `json:"at"`
}

// Running reports whether the reviewer still works on the review. No review runs when there is none.
func (r *AgentReview) Running() bool {
	return r != nil && r.State == AgentReviewRunning
}

// RunningOn reports whether the reviewer still works on that commit.
func (r *AgentReview) RunningOn(commit string) bool {
	return r.Running() && r.Commit == commit
}

// RunningBy reports whether the review is still in the hands of that incarnation of the reviewer.
func (r *AgentReview) RunningBy(reviewer, incarnation string) bool {
	return r.Running() && r.Session == reviewer && r.Incarnation == incarnation
}

// HoldsBack reports whether the review keeps the pull request from its merge at that head: the
// reviewer still reads this commit, or asked to change it.
func (r *AgentReview) HoldsBack(head string) bool {
	return r.RunningOn(head) || (r != nil && r.State == AgentReviewChanges && r.Commit == head)
}

// Stale reports whether the pull request moved on since the reviewed commit.
func (r *AgentReview) Stale(head string) bool {
	return r.Commit != head
}

// Reviewer is what the session that holds a review has become.
type Reviewer struct {
	Session     string
	Incarnation string
	Archived    bool
	Live        bool
}

// Settled returns the review as it stands now, a running one whose reviewer is gone, replaced,
// archived or no longer live becoming failed.
func (r *AgentReview) Settled(reviewer Reviewer) *AgentReview {
	if !r.Running() {
		return r
	}
	if r.RunningBy(reviewer.Session, reviewer.Incarnation) && !reviewer.Archived && reviewer.Live {
		return r
	}
	return r.Failed()
}

// Failed returns the review as it stands once its reviewer can no longer give a verdict.
func (r *AgentReview) Failed() *AgentReview {
	failed := *r
	failed.State = AgentReviewFailed
	return &failed
}

// Decided returns the review with the verdict of its reviewer.
func (r *AgentReview) Decided(verdict AgentReviewState, summary string, axes []AxisRemarks, decidedAt time.Time) *AgentReview {
	decided := *r
	decided.State = verdict
	decided.Summary = summary
	decided.Axes = axes
	decided.At = decidedAt
	return &decided
}
