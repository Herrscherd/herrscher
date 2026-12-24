package sessionforge

import (
	"cmp"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/forge"
)

// Waiting is an open pull request of a session. AwaitsUser tells that only a person can move it on.
type Waiting struct {
	Session    Session
	AwaitsUser bool
}

// Inbox lists the open pull requests of the sessions that visible accepts, those that await the
// user first.
func (d *Desk) Inbox(visible func(session string) bool) []Waiting {
	waiting := []Waiting{}
	sessions := d.needs.Store.ForgeSessions()
	for index := range sessions {
		sess := sessions[index]
		if sess.PullRequest.Number == 0 || sess.PullRequest.State != contracts.PullRequestOpen || !visible(sess.Name) {
			continue
		}
		waiting = append(waiting, Waiting{Session: sess, AwaitsUser: awaitsUser(sess.PullRequest, sess.Reviewers)})
	}
	slices.SortStableFunc(waiting, compareWaiting)
	return waiting
}

func compareWaiting(left, right Waiting) int {
	if left.AwaitsUser != right.AwaitsUser {
		if left.AwaitsUser {
			return -1
		}
		return 1
	}
	return cmp.Compare(left.Session.Name, right.Session.Name)
}

func awaitsUser(record forge.PullRequestRecord, reviewers forge.PullRequestReviewers) bool {
	if heldByReview(record) || record.Draft || record.Merge != contracts.MergeStateClean {
		return false
	}
	if record.Checks != contracts.ChecksPassed && record.Checks != contracts.ChecksNone {
		return false
	}
	return reviewers.CurrentFor(record.Revision) && !reviewers.ChangesRequested() && !reviewers.StaleApprovalOnly()
}

func heldByReview(record forge.PullRequestRecord) bool {
	review := record.Review
	return review != nil && review.Commit == record.HeadSHA && (review.State == forge.AgentReviewRunning || review.State == forge.AgentReviewChanges)
}
