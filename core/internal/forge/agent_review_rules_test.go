package forge_test

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/forge"
)

const (
	reviewedCommit = "aaa"
	laterCommit    = "bbb"
)

func TestOnlyARunningOrChangesReviewOfTheHeadHoldsThePullRequestBack(t *testing.T) {
	cases := []struct {
		state forge.AgentReviewState
		holds bool
	}{
		{state: forge.AgentReviewRunning, holds: true},
		{state: forge.AgentReviewChanges, holds: true},
		{state: forge.AgentReviewApproved},
		{state: forge.AgentReviewFailed},
	}
	for _, tc := range cases {
		t.Run(tc.state.String(), func(t *testing.T) {
			review := &forge.AgentReview{Commit: reviewedCommit, State: tc.state}
			if holds := review.HoldsBack(reviewedCommit); holds != tc.holds {
				t.Fatalf("held at the reviewed commit = %t, want %t", holds, tc.holds)
			}
			if review.HoldsBack(laterCommit) {
				t.Fatal("a review of an older commit holds the pull request back")
			}
		})
	}
	var none *forge.AgentReview
	if none.HoldsBack(reviewedCommit) || none.Running() {
		t.Fatal("a pull request without a review is held back")
	}
}

func TestARunningReviewBelongsToOneIncarnationOfItsReviewer(t *testing.T) {
	review := &forge.AgentReview{Session: "rev", Incarnation: "i1", Commit: reviewedCommit, State: forge.AgentReviewRunning}
	if !review.RunningBy("rev", "i1") {
		t.Fatal("the reviewer does not hold its own running review")
	}
	if review.RunningBy("rev", "i2") || review.RunningBy("other", "i1") || review.Failed().RunningBy("rev", "i1") {
		t.Fatal("the review is held by somebody else than its running reviewer")
	}
}

func TestAnOutcomeLeavesTheReviewItComesFromUntouched(t *testing.T) {
	review := forge.AgentReview{Commit: reviewedCommit, State: forge.AgentReviewRunning}
	decidedAt := time.Unix(1, 0)

	decided := review.Decided(forge.AgentReviewChanges, "rename it", decidedAt)

	if decided.State != forge.AgentReviewChanges || decided.Summary != "rename it" || !decided.At.Equal(decidedAt) || decided.Commit != reviewedCommit {
		t.Fatalf("decided review = %+v", decided)
	}
	if review.Failed().State != forge.AgentReviewFailed || review.State != forge.AgentReviewRunning {
		t.Fatalf("review after its outcomes = %+v, want it still running", review)
	}
}
