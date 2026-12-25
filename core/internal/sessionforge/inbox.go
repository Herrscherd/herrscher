package sessionforge

import (
	"cmp"
	"context"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/forge"
)

// Waiting is an open pull request of a session. AwaitsUser tells that only a person can move it on.
// Mine tells whether the connected account opened it, and ReviewRequested whether that account still
// owes it a decision. Both are nil while the connected account is not known.
type Waiting struct {
	Session         Session
	AwaitsUser      bool
	Mine            *bool
	ReviewRequested *bool
}

// Inbox lists the open pull requests of the sessions that visible accepts, those that await the
// user first. It asks the forge for the connected account once per forge host.
func (d *Desk) Inbox(ctx context.Context, visible func(session string) bool) ([]Waiting, error) {
	waiting := []Waiting{}
	sessions := d.needs.Store.ForgeSessions()
	known := newViewers(d.needs.Viewer)
	for index := range sessions {
		sess := sessions[index]
		if sess.PullRequest.Number == 0 || sess.PullRequest.State != contracts.PullRequestOpen || !visible(sess.Name) {
			continue
		}
		viewer, err := known.ofPull(ctx, sess.PullRequest.URL)
		if err != nil {
			return nil, err
		}
		waiting = append(waiting, Waiting{
			Session:         sess,
			AwaitsUser:      awaitsUser(sess.PullRequest, sess.Reviewers),
			Mine:            mineOf(sess.PullRequest, viewer),
			ReviewRequested: reviewRequestedOf(sess.PullRequest, sess.Reviewers, viewer),
		})
	}
	slices.SortStableFunc(waiting, compareWaiting)
	return waiting, nil
}

func mineOf(record forge.PullRequestRecord, viewer string) *bool {
	if viewer == "" || record.Author == "" {
		return nil
	}
	mine := SameAccount(record.Author, viewer)
	return &mine
}

func reviewRequestedOf(record forge.PullRequestRecord, reviewers forge.PullRequestReviewers, viewer string) *bool {
	if viewer == "" || !reviewers.CurrentFor(record.Revision) {
		return nil
	}
	requested := !slices.ContainsFunc(reviewers.Reviewers, func(reviewer forge.PullRequestReviewer) bool {
		return SameAccount(reviewer.Account, viewer) && decides(reviewer.State)
	})
	return &requested
}

func decides(state contracts.ReviewerState) bool {
	return state == contracts.ReviewerApproved || state == contracts.ReviewerChangesRequested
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
	if record.Review.HoldsBack(record.HeadSHA) || record.Draft || record.Merge != contracts.MergeStateClean {
		return false
	}
	return reviewers.CurrentFor(record.Revision) && !reviewers.ChangesRequested() && !reviewers.StaleApprovalOnly()
}
