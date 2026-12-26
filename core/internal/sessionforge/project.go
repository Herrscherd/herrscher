package sessionforge

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/forge"
)

const (
	recentClosedPulls  = 30
	recentClosedIssues = 30
	recentClosedWindow = 14 * 24 * time.Hour
)

// PullList is a listing of pull requests: the open ones first, then the recently merged or closed ones. Truncated tells that more open pull requests exist, and Viewer is the connected account's login, empty when unknown. SentInFull tells that the agent of a session reads the facts of the items a message names.
type PullList struct {
	Items      []contracts.PullRequestSummary
	Viewer     string
	Truncated  bool
	SentInFull bool
}

// ProjectIssues lists the open issues of the repository whose clone is at dir, then the issues closed recently.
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
	list.Items = slices.Concat(list.Items, tracker.recentlyClosedIssues(ctx))
	list.Viewer = d.viewerOf(ctx, tracker.forge)
	list.SentInFull = true
	return list, nil
}

func (o origin) recentlyClosedIssues(ctx context.Context) []contracts.Issue {
	query := contracts.IssueQuery{State: contracts.IssueClosed, UpdatedSince: time.Now().Add(-recentClosedWindow)}
	closed, _, err := forge.CollectUpTo(ctx, recentClosedIssues, isIssueOnly, func(ctx context.Context, page contracts.PageRequest) (contracts.Page[contracts.Issue], error) {
		return o.forge.Issues(ctx, o.repo, query, page)
	})
	if err != nil {
		slog.Warn("recently closed issues not listed, the open ones are served", "repo", o.repo.String(), "err", err)
		return nil
	}
	return closed
}

func (d *Desk) viewerOf(ctx context.Context, client contracts.Forge) string {
	ctx, cancel := context.WithTimeout(ctx, d.needs.AccountLimit)
	defer cancel()
	return connectionLogin(ctx, client)
}

// ProjectPulls lists the open pull requests of the repository whose clone is at dir, then the recently merged or closed ones.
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
	open, truncated, err := listPulls(ctx, lister, tracker.repo, []contracts.PullRequestState{contracts.PullRequestOpen}, defaultIssues)
	if err != nil {
		return PullList{}, err
	}
	items := slices.Concat(open, recentlyClosedPulls(ctx, lister, tracker.repo))
	return PullList{Items: items, Viewer: d.viewerOf(ctx, tracker.forge), Truncated: truncated, SentInFull: true}, nil
}

func recentlyClosedPulls(ctx context.Context, lister contracts.PullRequestLister, repo contracts.ForgeRepoRef) []contracts.PullRequestSummary {
	closed, _, err := listPulls(ctx, lister, repo, []contracts.PullRequestState{contracts.PullRequestMerged, contracts.PullRequestClosed}, recentClosedPulls)
	if errors.Is(err, contracts.ErrInvalidPullRequestQuery) {
		return nil
	}
	if err != nil {
		slog.Warn("recently closed pull requests not listed, the open ones are served", "repo", repo.String(), "err", err)
		return nil
	}
	return closed
}

func listPulls(ctx context.Context, lister contracts.PullRequestLister, repo contracts.ForgeRepoRef, states []contracts.PullRequestState, limit int) ([]contracts.PullRequestSummary, bool, error) {
	query := contracts.PullRequestQuery{States: states}
	return forge.CollectUpTo(ctx, limit, keepEveryPull, func(ctx context.Context, page contracts.PageRequest) (contracts.Page[contracts.PullRequestSummary], error) {
		return lister.PullRequests(ctx, repo, query, page)
	})
}

func (d *Desk) projectOrigin(ctx context.Context, dir string) (origin, error) {
	return d.origin(ctx, workTree{git: d.needs.Git, dir: dir}, contracts.EffectRead)
}

func keepEveryPull(contracts.PullRequestSummary) bool { return true }
