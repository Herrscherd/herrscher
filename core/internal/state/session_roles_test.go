package state

import (
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/forge"
)

func TestAReviewerIsSeenOnlyWhileItsReviewRuns(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	review := &forge.AgentReview{PullRequest: 7, Session: "rev", Incarnation: "i1", State: forge.AgentReviewRunning}
	must(t, s.AddSessionInSlot(Session{Name: "pr", AgentReview: review}, nil))
	if !s.ReadSessionRoles().Reviewing("rev", "i1") {
		t.Fatal("a running review is not seen on its reviewer")
	}
	if s.ReadSessionRoles().Reviewing("rev", "i2") {
		t.Fatal("a review is seen on a replaced incarnation of its reviewer")
	}
	decided := NewState(filepath.Join(t.TempDir(), "decided.json"))
	must(t, decided.AddSessionInSlot(Session{Name: "pr", AgentReview: review.Decided(forge.AgentReviewApproved, "", nil, review.At)}, nil))
	if decided.ReadSessionRoles().Reviewing("rev", "i1") {
		t.Fatal("a decided review still makes its reviewer a reviewer")
	}
}

func TestOpenPullRequestsCountTheSessionAndItsDescendantsOnce(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSessionInSlot(Session{Name: "lead", PullRequest: 1, PullRequestState: contracts.PullRequestOpen}, nil))
	must(t, s.AddSessionInSlot(Session{Name: "w1", Parent: "lead", PullRequest: 2, PullRequestState: contracts.PullRequestOpen}, nil))
	must(t, s.AddSessionInSlot(Session{Name: "w2", Parent: "w1", PullRequest: 2, PullRequestState: contracts.PullRequestOpen}, nil))
	must(t, s.AddSessionInSlot(Session{Name: "w3", Parent: "lead", PullRequest: 3, PullRequestState: contracts.PullRequestMerged}, nil))
	must(t, s.AddSessionInSlot(Session{Name: "other", PullRequest: 4, PullRequestState: contracts.PullRequestOpen}, nil))
	if got := s.ReadSessionRoles().OpenPullRequests("lead"); got != 2 {
		t.Fatalf("open pull requests of lead = %d, want 2 (1 and 2, the merged 3 and the unrelated 4 excluded)", got)
	}
	if got := s.ReadSessionRoles().OpenPullRequests("w1"); got != 1 {
		t.Fatalf("open pull requests of w1 = %d, want 1", got)
	}
}

func TestOpenPullRequestsOfTwoProjectsWithTheSameNumberCountTwice(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSessionInSlot(Session{Name: "lead", Project: "alpha", PullRequest: 7, PullRequestState: contracts.PullRequestOpen}, nil))
	must(t, s.AddSessionInSlot(Session{Name: "w1", Parent: "lead", Project: "beta", PullRequest: 7, PullRequestState: contracts.PullRequestOpen}, nil))
	must(t, s.AddSessionInSlot(Session{Name: "w2", Parent: "lead", Project: "beta", PullRequest: 7, PullRequestState: contracts.PullRequestOpen}, nil))
	if got := s.ReadSessionRoles().OpenPullRequests("lead"); got != 2 {
		t.Fatalf("open pull requests of lead = %d, want 2: number 7 of alpha and number 7 of beta", got)
	}
}
