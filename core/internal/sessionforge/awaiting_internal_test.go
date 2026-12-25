package sessionforge

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/forge"
)

const reviewedHead = "1111111111111111111111111111111111111111"

func reviewersAt(revision contracts.Revision, reviewers ...forge.PullRequestReviewer) forge.PullRequestReviewers {
	return forge.PullRequestReviewers{Revision: revision, Known: true, Reviewers: reviewers}
}

func reviewerIn(account string, reviewerState contracts.ReviewerState) forge.PullRequestReviewer {
	return forge.PullRequestReviewer{Account: account, State: reviewerState}
}

func TestAwaitsUserFollowsAnApprovalAcrossAPush(t *testing.T) {
	ready := forge.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateClean, Checks: contracts.ChecksPassed}
	pushed := forge.PullRequestRecord{Revision: "r2", Merge: contracts.MergeStateClean, Checks: contracts.ChecksPassed}
	approved := reviewerIn("ana", contracts.ReviewerApproved)
	staleApproval := forge.PullRequestReviewer{Account: "ana", State: contracts.ReviewerApproved, Stale: true}
	if !awaitsUser(ready, reviewersAt("r1", approved)) {
		t.Fatal("an approval on the head must make the pull request ready")
	}
	if awaitsUser(pushed, reviewersAt("r2", staleApproval)) {
		t.Fatal("a reread after a push must not count the approval on the previous head")
	}
	if !awaitsUser(pushed, reviewersAt("r2", approved)) {
		t.Fatal("an approval on the new head must make the pull request ready again")
	}
}

func reviewedRecord(record forge.PullRequestRecord, commit string, reviewState forge.AgentReviewState) forge.PullRequestRecord {
	record.HeadSHA = reviewedHead
	record.Review = &forge.AgentReview{Commit: commit, State: reviewState}
	return record
}

func TestAwaitsUserIsTheReadyToMergeRule(t *testing.T) {
	ready := forge.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateClean, Checks: contracts.ChecksPassed}
	approvedAt := reviewersAt("r1", reviewerIn("ana", contracts.ReviewerApproved))
	cases := []struct {
		name      string
		record    forge.PullRequestRecord
		reviewers forge.PullRequestReviewers
		want      bool
	}{
		{"clean and ready with current reviewers", ready, approvedAt, true},
		{"draft stays with the agent", forge.PullRequestRecord{Revision: "r1", Draft: true, Merge: contracts.MergeStateClean, Checks: contracts.ChecksPassed}, reviewersAt("r1"), false},
		{"blocked waits on checks or reviews", forge.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateBlocked}, reviewersAt("r1"), false},
		{"conflicting waits on the agent", forge.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateConflicting}, reviewersAt("r1"), false},
		{"clean with a failed check still awaits the user", forge.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateClean, Checks: contracts.ChecksFailed}, reviewersAt("r1"), true},
		{"clean with a pending check still awaits the user", forge.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateClean, Checks: contracts.ChecksPending}, reviewersAt("r1"), true},
		{"clean with an action-required check still awaits the user", forge.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateClean, Checks: contracts.ChecksActionRequired}, reviewersAt("r1"), true},
		{"clean with unknown checks still awaits the user", forge.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateClean, Checks: contracts.ChecksUnknown}, reviewersAt("r1"), true},
		{"clean without any check is ready", forge.PullRequestRecord{Revision: "r1", Merge: contracts.MergeStateClean, Checks: contracts.ChecksNone}, approvedAt, true},
		{"a changes request from a reviewer hands it back to the agent", ready, reviewersAt("r1", reviewerIn("ana", contracts.ReviewerChangesRequested)), false},
		{"a changes request among approvals still hands it back", ready, reviewersAt("r1", reviewerIn("ana", contracts.ReviewerApproved), reviewerIn("bo", contracts.ReviewerChangesRequested)), false},
		{"approvals, comments and pending reviews keep it ready", ready, reviewersAt("r1", reviewerIn("ana", contracts.ReviewerApproved), reviewerIn("bo", contracts.ReviewerCommented), reviewerIn("cy", contracts.ReviewerPending)), true},
		{"a clean pull request without any approval waits for the user", ready, reviewersAt("r1"), true},
		{"a stale approval does not make it ready", ready, reviewersAt("r1", forge.PullRequestReviewer{Account: "ana", State: contracts.ReviewerApproved, Stale: true}), false},
		{"unknown reviewers do not make it ready", ready, forge.PullRequestReviewers{Revision: "r1"}, false},
		{"reviewers read on another revision do not make it ready", ready, reviewersAt("r0"), false},
		{"a review running on the head does not wait for the user", reviewedRecord(ready, reviewedHead, forge.AgentReviewRunning), approvedAt, false},
		{"a changes verdict on the head hands it back to the agent", reviewedRecord(ready, reviewedHead, forge.AgentReviewChanges), approvedAt, false},
		{"a review of an older head does not hold the pull request", reviewedRecord(ready, "older", forge.AgentReviewRunning), approvedAt, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := awaitsUser(tc.record, tc.reviewers); got != tc.want {
				t.Fatalf("awaitsUser = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMineAndReviewRequestedFollowTheConnectedLogin(t *testing.T) {
	opened := forge.PullRequestRecord{Revision: "r1", Author: "Shan-Bot"}
	cases := []struct {
		name          string
		record        forge.PullRequestRecord
		reviewers     forge.PullRequestReviewers
		viewer        string
		wantMine      *bool
		wantRequested *bool
	}{
		{"the connected login is compared without regard to case", opened, reviewersAt("r1"), "shan-bot", boolPtr(true), boolPtr(true)},
		{"another login is not mine", opened, reviewersAt("r1"), "ana", boolPtr(false), boolPtr(true)},
		{"an unknown login leaves both absent", opened, reviewersAt("r1"), "", nil, nil},
		{"an unknown author leaves mine absent", forge.PullRequestRecord{Revision: "r1"}, reviewersAt("r1"), "ana", nil, boolPtr(true)},
		{"an approval by the connected login is no longer requested", opened, reviewersAt("r1", reviewerIn("ANA", contracts.ReviewerApproved)), "ana", boolPtr(false), boolPtr(false)},
		{"a changes request by the connected login is no longer requested", opened, reviewersAt("r1", reviewerIn("ana", contracts.ReviewerChangesRequested)), "ana", boolPtr(false), boolPtr(false)},
		{"a comment is not a decision, so the review is still requested", opened, reviewersAt("r1", reviewerIn("ana", contracts.ReviewerCommented)), "ana", boolPtr(false), boolPtr(true)},
		{"reviewers read on another revision leave requested absent", opened, reviewersAt("r0"), "ana", boolPtr(false), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertOptional(t, "mine", mineOf(tc.record, tc.viewer), tc.wantMine)
			assertOptional(t, "reviewRequested", reviewRequestedOf(tc.record, tc.reviewers, tc.viewer), tc.wantRequested)
		})
	}
}

func boolPtr(value bool) *bool {
	return &value
}

func assertOptional(t *testing.T, name string, got, want *bool) {
	t.Helper()
	switch {
	case want == nil && got != nil:
		t.Fatalf("%s = %v, want absent", name, *got)
	case want != nil && (got == nil || *got != *want):
		t.Fatalf("%s = %v, want %v", name, got, *want)
	}
}
