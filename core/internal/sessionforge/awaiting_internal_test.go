package sessionforge

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge"
)

const reviewedHead = "1111111111111111111111111111111111111111"

func reviewersAt(revision contractsforge.Revision, reviewers ...forge.PullRequestReviewer) forge.PullRequestReviewers {
	return forge.PullRequestReviewers{Revision: revision, Known: true, Reviewers: reviewers}
}

func reviewerIn(account string, reviewerState contractsforge.ReviewerState) forge.PullRequestReviewer {
	return forge.PullRequestReviewer{Account: account, State: reviewerState}
}

func TestAwaitsUserFollowsAnApprovalAcrossAPush(t *testing.T) {
	ready := forge.PullRequestRecord{Revision: "r1", Merge: contractsforge.MergeStateClean, Checks: contracts.ChecksPassed}
	pushed := forge.PullRequestRecord{Revision: "r2", Merge: contractsforge.MergeStateClean, Checks: contracts.ChecksPassed}
	approved := reviewerIn("ana", contractsforge.ReviewerApproved)
	staleApproval := forge.PullRequestReviewer{Account: "ana", State: contractsforge.ReviewerApproved, Stale: true}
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
	ready := forge.PullRequestRecord{Revision: "r1", Merge: contractsforge.MergeStateClean, Checks: contracts.ChecksPassed}
	approvedAt := reviewersAt("r1", reviewerIn("ana", contractsforge.ReviewerApproved))
	cases := []struct {
		name      string
		record    forge.PullRequestRecord
		reviewers forge.PullRequestReviewers
		want      bool
	}{
		{"clean and ready with current reviewers", ready, approvedAt, true},
		{"draft stays with the agent", forge.PullRequestRecord{Revision: "r1", Draft: true, Merge: contractsforge.MergeStateClean, Checks: contracts.ChecksPassed}, reviewersAt("r1"), false},
		{"blocked waits on checks or reviews", forge.PullRequestRecord{Revision: "r1", Merge: contractsforge.MergeStateBlocked}, reviewersAt("r1"), false},
		{"conflicting waits on the agent", forge.PullRequestRecord{Revision: "r1", Merge: contractsforge.MergeStateConflicting}, reviewersAt("r1"), false},
		{"clean with a failed check still awaits the user", forge.PullRequestRecord{Revision: "r1", Merge: contractsforge.MergeStateClean, Checks: contracts.ChecksFailed}, reviewersAt("r1"), true},
		{"clean with a pending check still awaits the user", forge.PullRequestRecord{Revision: "r1", Merge: contractsforge.MergeStateClean, Checks: contracts.ChecksPending}, reviewersAt("r1"), true},
		{"clean with an action-required check still awaits the user", forge.PullRequestRecord{Revision: "r1", Merge: contractsforge.MergeStateClean, Checks: contracts.ChecksActionRequired}, reviewersAt("r1"), true},
		{"clean with unknown checks still awaits the user", forge.PullRequestRecord{Revision: "r1", Merge: contractsforge.MergeStateClean, Checks: contracts.ChecksUnknown}, reviewersAt("r1"), true},
		{"clean without any check is ready", forge.PullRequestRecord{Revision: "r1", Merge: contractsforge.MergeStateClean, Checks: contracts.ChecksNone}, approvedAt, true},
		{"a changes request from a reviewer hands it back to the agent", ready, reviewersAt("r1", reviewerIn("ana", contractsforge.ReviewerChangesRequested)), false},
		{"a changes request among approvals still hands it back", ready, reviewersAt("r1", reviewerIn("ana", contractsforge.ReviewerApproved), reviewerIn("bo", contractsforge.ReviewerChangesRequested)), false},
		{"approvals, comments and pending reviews keep it ready", ready, reviewersAt("r1", reviewerIn("ana", contractsforge.ReviewerApproved), reviewerIn("bo", contractsforge.ReviewerCommented), reviewerIn("cy", contractsforge.ReviewerPending)), true},
		{"a clean pull request without any approval waits for the user", ready, reviewersAt("r1"), true},
		{"a stale approval does not make it ready", ready, reviewersAt("r1", forge.PullRequestReviewer{Account: "ana", State: contractsforge.ReviewerApproved, Stale: true}), false},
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

func TestMineFollowsTheConnectedLogin(t *testing.T) {
	opened := forge.PullRequestRecord{Revision: "r1", Author: "Alice-Bot"}
	cases := []struct {
		name     string
		record   forge.PullRequestRecord
		viewer   string
		wantMine *bool
	}{
		{"the connected login is compared without regard to case", opened, "alice-bot", boolPtr(true)},
		{"another login is not mine", opened, "ana", boolPtr(false)},
		{"an unknown login leaves mine absent", opened, "", nil},
		{"an unknown author leaves mine absent", forge.PullRequestRecord{Revision: "r1"}, "ana", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertOptional(t, "mine", mineOf(tc.record, tc.viewer), tc.wantMine)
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
