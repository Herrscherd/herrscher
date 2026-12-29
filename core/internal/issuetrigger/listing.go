package issuetrigger

import (
	"context"
	"errors"
	"time"

	"github.com/Herrscherd/herrscher-contracts/forge"
)

type listingReader struct {
	forge       forge.Forge
	repo        forge.RepoRef
	query       forge.IssueQuery
	revision    forge.Revision
	conditional forge.ConditionalIssues
	notModified bool
	latest      time.Time
	revisionOut forge.Revision
}

func newListingReader(forgeClient forge.Forge, repo forge.RepoRef, query forge.IssueQuery, revision forge.Revision) *listingReader {
	reader := &listingReader{forge: forgeClient, repo: repo, query: query, revision: revision}
	if conditional, ok := forgeClient.(forge.ConditionalIssues); ok {
		reader.conditional = conditional
	}
	return reader
}

func (r *listingReader) keep(issue forge.Issue, taken map[int]bool) bool {
	if issue.UpdatedAt.After(r.latest) {
		r.latest = issue.UpdatedAt
	}
	return !issue.IsPullRequest && Trusted(issue.Author) && !taken[issue.Ref.Number()]
}

func (r *listingReader) fetch(ctx context.Context, page forge.PageRequest) (forge.Page[forge.Issue], error) {
	if r.conditional == nil {
		return r.forge.Issues(ctx, r.repo, r.query, page)
	}
	since := forge.Revision("")
	if page.Cursor == "" {
		since = r.revision
	}
	listing, err := r.conditional.IssuesSince(ctx, r.repo, r.query, page, since)
	if errors.Is(err, forge.ErrNotModified) {
		r.notModified = true
		return forge.Page[forge.Issue]{}, nil
	}
	if err != nil {
		return forge.Page[forge.Issue]{}, err
	}
	if page.Cursor == "" {
		r.revisionOut = listing.Revision
	}
	return listing.Page, nil
}
