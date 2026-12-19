package host

import (
	"context"
	"encoding/json"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	nsForge         = "forge"
	verbForgeIssues = "issues"
	verbForgePulls  = "pulls"
)

type forgeListingError struct {
	key clitext.Key
}

func (r forgeListingError) Error() string { return string(r.key) }

type pullRequestView struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	Head   string `json:"head"`
	Base   string `json:"base"`
	Draft  bool   `json:"draft"`
	Author string `json:"author"`
}

type pullListing struct {
	PullRequests []pullRequestView `json:"pullRequests"`
	Truncated    bool              `json:"truncated"`
}

func forgeFamilyNode(messages *clitext.Messages, lang languageSource, store *state.State, gate repositoryGate, opener sessionOpener) (contracts.FamilyNode, error) {
	var failures []error
	prs := newSessionPRs(messages, lang, store, gate, opener, sessionPRForgeLimit, nil, nil)
	node := contracts.Family(
		cli.TreeName(nsForge, &failures), contracts.RoleViewer,
		forgeIssuesLeaf(cli.TreeName(verbForgeIssues, &failures), prs, lang),
		forgePullsLeaf(cli.TreeName(verbForgePulls, &failures), prs, messages, lang),
	)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func forgeIssuesLeaf(name contracts.Name, prs sessionPRs, lang languageSource) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		ctx, cancel := context.WithTimeout(ctx, prs.forgeLimit)
		defer cancel()
		target, err := prs.projectTarget(ctx, lang, input.Get(paramProject), input.Get(paramRepo))
		if err != nil {
			return contracts.Result{}, err
		}
		issues, truncated, err := forge.CollectUpTo(ctx, defaultIssues, isIssueOnly, func(ctx context.Context, page contracts.PageRequest) (contracts.Page[contracts.Issue], error) {
			return target.forge.Issues(ctx, target.repo, contracts.IssueQuery{}, page)
		})
		if err != nil {
			return contracts.Result{}, prs.failure(target.language, err)
		}
		views := make([]issueView, 0, len(issues))
		for index := range issues {
			view := viewOfIssue(issues[index])
			view.Body = ""
			views = append(views, view)
		}
		b, err := json.Marshal(issueListing{Issues: views, Truncated: truncated})
		return contracts.DataResult(string(b)), err
	}).Reach(contracts.UIReachAll()).
		Param(paramProject, clitext.CmdParamForgeProject, true).
		Param(paramRepo, clitext.CmdParamForgeRepo, false)
}

func forgePullsLeaf(name contracts.Name, prs sessionPRs, messages *clitext.Messages, lang languageSource) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		ctx, cancel := context.WithTimeout(ctx, prs.forgeLimit)
		defer cancel()
		target, err := prs.projectTarget(ctx, lang, input.Get(paramProject), input.Get(paramRepo))
		if err != nil {
			return contracts.Result{}, err
		}
		lister, ok := target.forge.(contracts.PullRequestLister)
		if !ok {
			return contracts.Result{}, messages.Failure(target.language, forgeListingError{key: clitext.ForgePullsUnsupported}, clitext.ForgePullsUnsupported, clitext.Params{clitext.ParamName: forgeport.Name()})
		}
		pulls, truncated, err := forge.CollectUpTo(ctx, defaultIssues, keepEveryPullRequest, func(ctx context.Context, page contracts.PageRequest) (contracts.Page[contracts.PullRequestSummary], error) {
			return lister.OpenPullRequests(ctx, target.repo, page)
		})
		if err != nil {
			return contracts.Result{}, prs.failure(target.language, err)
		}
		views := make([]pullRequestView, 0, len(pulls))
		for index := range pulls {
			views = append(views, viewOfPullRequest(pulls[index]))
		}
		b, err := json.Marshal(pullListing{PullRequests: views, Truncated: truncated})
		return contracts.DataResult(string(b)), err
	}).Reach(contracts.UIReachAll()).
		Param(paramProject, clitext.CmdParamForgeProject, true).
		Param(paramRepo, clitext.CmdParamForgeRepo, false)
}

func keepEveryPullRequest(contracts.PullRequestSummary) bool { return true }

func viewOfPullRequest(pull contracts.PullRequestSummary) pullRequestView {
	return pullRequestView{
		Number: pull.Ref().Number(),
		Title:  pull.Title(),
		URL:    pull.URL(),
		Head:   pull.Head().String(),
		Base:   pull.Base().String(),
		Draft:  pull.Draft(),
		Author: pull.Author(),
	}
}
