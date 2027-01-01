package forge

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrPullRequestRecorded reports a session that already holds a pull request.
	ErrPullRequestRecorded = localized.NewSentinel(clitext.StateFaultPullRequestRecorded, "session already has a pull request")
	// ErrPullRequestOpening reports a session whose pull request another open is still creating.
	ErrPullRequestOpening = localized.NewSentinel(clitext.StateFaultPullRequestOpening, "session pull request is already being opened")
	// ErrPullRequestMismatch reports a refresh of a pull request other than the one the session records.
	ErrPullRequestMismatch = localized.NewSentinel(clitext.StateFaultPullRequestMismatch, "session records another pull request")
)

// PullRequestRecord is the pull request of a session as the host last read it from the forge.
// Number zero means the session has none. State is zero while it is not known yet.
type PullRequestRecord struct {
	Number       int
	State        contracts.PullRequestState
	Draft        bool
	URL          string
	Title        string
	Revision     forge.Revision
	HeadSHA      string
	Merge        forge.MergeState
	Checks       contracts.ChecksState
	LatestReview forge.ReviewID
	Author       string
	Added        *int
	Removed      *int
	Review       *AgentReview
}

// NewPullRequestRecord returns the record of pull request number as the forge last reported it.
func NewPullRequestRecord(number int, pull forge.PullRequest) PullRequestRecord {
	return PullRequestRecord{
		Number:       number,
		State:        pull.State,
		Draft:        pull.Draft,
		URL:          pull.URL,
		Title:        pull.Title,
		Revision:     pull.Revision,
		HeadSHA:      pull.HeadSHA.String(),
		Merge:        pull.Merge,
		Checks:       pull.Checks,
		LatestReview: pull.LatestReview,
		Author:       pull.Author.Login,
		Added:        pull.Additions,
		Removed:      pull.Deletions,
	}
}

// SameAs reports whether other holds the same values, comparing the line counts by value.
func (r PullRequestRecord) SameAs(other PullRequestRecord) bool {
	return sameCount(r.Added, other.Added) && sameCount(r.Removed, other.Removed) &&
		r.withoutCounts() == other.withoutCounts()
}

func (r PullRequestRecord) withoutCounts() PullRequestRecord {
	r.Added = nil
	r.Removed = nil
	return r
}

func sameCount(left, right *int) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

// Ended reports whether the pull request is merged or closed.
func (r PullRequestRecord) Ended() bool {
	return r.Number > 0 && (r.State == contracts.PullRequestClosed || r.State == contracts.PullRequestMerged)
}

// Known reports whether the record names a pull request with a positive number and a state
// the forge reports. Only a known record can be shown as a [contracts.SessionPullRequest].
func (r PullRequestRecord) Known() bool {
	if r.Number <= 0 {
		return false
	}
	switch r.State {
	case contracts.PullRequestOpen, contracts.PullRequestClosed, contracts.PullRequestMerged:
		return true
	}
	return false
}
