package sessionforge

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/forge"
)

// PullList is a listing of open pull requests. Truncated tells that there are more, and Viewer is the connected account's login, empty when unknown.
type PullList struct {
	Items     []contracts.PullRequestSummary
	Viewer    string
	Truncated bool
}

// ProjectIssues lists the open issues of the repository whose clone is at dir.
func (d *Desk) ProjectIssues(ctx context.Context, dir string) (IssueList, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	tracker, err := d.projectOrigin(ctx, dir)
	if err != nil {
		return IssueList{}, err
	}
	list, err := tracker.issues(ctx, IssueFilter{})
	if err != nil {
		return IssueList{}, err
	}
	list.Viewer = d.viewerOf(ctx, tracker.forge)
	return list, nil
}

func (d *Desk) viewerOf(ctx context.Context, client contracts.Forge) string {
	ctx, cancel := context.WithTimeout(ctx, d.needs.AccountLimit)
	defer cancel()
	return connectionLogin(ctx, client)
}

// ProjectPulls lists the open pull requests of the repository whose clone is at dir.
func (d *Desk) ProjectPulls(ctx context.Context, dir string) (PullList, error) {
	ctx, cancel := d.bounded(ctx)
	defer cancel()
	tracker, err := d.projectOrigin(ctx, dir)
	if err != nil {
		return PullList{}, err
	}
	lister, ok := tracker.forge.(contracts.PullRequestLister)
	if !ok {
		return PullList{}, ErrPullsUnsupported
	}
	pulls, truncated, err := forge.CollectUpTo(ctx, defaultIssues, keepEveryPull, func(ctx context.Context, page contracts.PageRequest) (contracts.Page[contracts.PullRequestSummary], error) {
		return lister.PullRequests(ctx, tracker.repo, contracts.PullRequestQuery{}, page)
	})
	if err != nil {
		return PullList{}, err
	}
	return PullList{Items: pulls, Viewer: d.viewerOf(ctx, tracker.forge), Truncated: truncated}, nil
}

func (d *Desk) projectOrigin(ctx context.Context, dir string) (origin, error) {
	return d.origin(ctx, workTree{git: d.needs.Git, dir: dir}, contracts.EffectRead)
}

func keepEveryPull(contracts.PullRequestSummary) bool { return true }
