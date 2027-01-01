package state

import "github.com/Herrscherd/herrscher/core/internal/forge"

// PullRequestRecord returns the pull request recorded on the session, with a zero Number when
// it has none.
func (s Session) PullRequestRecord() forge.PullRequestRecord {
	return forge.PullRequestRecord{
		Number:       s.PullRequest,
		State:        s.PullRequestState,
		Draft:        s.PullRequestDraft,
		URL:          s.PullRequestURL,
		Revision:     s.PullRequestRevision,
		HeadSHA:      s.PullRequestHeadSHA,
		Merge:        s.PullRequestMerge,
		Checks:       s.PullRequestChecks,
		LatestReview: s.PullRequestLatestReview,
		Author:       s.PullRequestAuthor,
		Added:        s.PullRequestAdded,
		Removed:      s.PullRequestRemoved,
		Review:       s.reviewOfPullRequest(),
	}
}

func (s Session) reviewOfPullRequest() *forge.AgentReview {
	if s.AgentReview == nil || s.PullRequest == 0 || s.AgentReview.PullRequest != s.PullRequest {
		return nil
	}
	return s.AgentReview
}

func setSessionPullRequest(session *Session, record forge.PullRequestRecord) {
	session.AgentReview = record.Review
	session.PullRequest = record.Number
	session.PullRequestState = record.State
	session.PullRequestDraft = record.Draft
	session.PullRequestURL = record.URL
	session.PullRequestRevision = record.Revision
	session.PullRequestHeadSHA = record.HeadSHA
	session.PullRequestMerge = record.Merge
	session.PullRequestChecks = record.Checks
	session.PullRequestLatestReview = record.LatestReview
	session.PullRequestAuthor = record.Author
	session.PullRequestAdded = record.Added
	session.PullRequestRemoved = record.Removed
}
