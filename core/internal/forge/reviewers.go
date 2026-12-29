package forge

import (
	"slices"

	"github.com/Herrscherd/herrscher-contracts/forge"
)

// PullRequestReviewer is one reviewer of the session's pull request and the state of their review.
type PullRequestReviewer struct {
	Account string              `json:"account"`
	State   forge.ReviewerState `json:"state"`
	Stale   bool                `json:"stale,omitempty"`
}

// PullRequestReviewers is the reviewer snapshot of a pull request at one revision.
type PullRequestReviewers struct {
	Revision  forge.Revision        `json:"revision,omitempty"`
	Known     bool                  `json:"known,omitempty"`
	Reviewers []PullRequestReviewer `json:"reviewers,omitempty"`
}

// CurrentFor reports whether the snapshot was read for the given revision.
func (r PullRequestReviewers) CurrentFor(revision forge.Revision) bool {
	return r.Known && r.Revision == revision
}

// StaleApprovalOnly reports whether reviewers approved, and every approval is on an older commit than the head.
func (r PullRequestReviewers) StaleApprovalOnly() bool {
	stale := false
	for _, reviewer := range r.Reviewers {
		if reviewer.State != forge.ReviewerApproved {
			continue
		}
		if !reviewer.Stale {
			return false
		}
		stale = true
	}
	return stale
}

// ChangesRequested reports whether a reviewer asked for changes.
func (r PullRequestReviewers) ChangesRequested() bool {
	return slices.ContainsFunc(r.Reviewers, func(reviewer PullRequestReviewer) bool {
		return reviewer.State == forge.ReviewerChangesRequested
	})
}

// Equal reports whether two snapshots hold the same reviewers at the same revision.
func (r PullRequestReviewers) Equal(other PullRequestReviewers) bool {
	return r.Revision == other.Revision && r.Known == other.Known && slices.Equal(r.Reviewers, other.Reviewers)
}
