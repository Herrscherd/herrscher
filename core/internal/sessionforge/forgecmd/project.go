package forgecmd

import (
	"context"
	"encoding/json"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
)

const (
	verbProjectIssues = "issues"
	verbProjectPulls  = "pulls"

	paramProject = "project"
	paramRepo    = "repo"
)

type pullListing struct {
	PullRequests []statusView `json:"pullRequests"`
	Truncated    bool         `json:"truncated"`
}

func (c commands) projectIssues(name naming) contracts.LeafNode {
	return c.onProject(name(verbProjectIssues), func(ctx context.Context, clone string) (any, error) {
		list, err := c.Desk.ProjectIssues(ctx, clone)
		return viewOfIssues(list), err
	})
}

func (c commands) projectPulls(name naming) contracts.LeafNode {
	return c.onProject(name(verbProjectPulls), func(ctx context.Context, clone string) (any, error) {
		list, err := c.Desk.ProjectPulls(ctx, clone)
		return viewOfPulls(list), err
	})
}

func (c commands) onProject(name contracts.Name, read func(ctx context.Context, clone string) (any, error)) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		clone, err := c.Clone(ctx, input.Get(paramProject), input.Get(paramRepo))
		if err != nil {
			return contracts.Result{}, err
		}
		view, err := read(ctx, clone)
		if err != nil {
			return contracts.Result{}, c.explain(clitext.CallerLanguage(ctx, c.CallerLanguage), err)
		}
		encoded, err := json.Marshal(view)
		if err != nil {
			return contracts.Result{}, err
		}
		return contracts.DataResult(string(encoded)), nil
	}).Reach(contracts.UIReachAll()).
		Param(paramProject, clitext.CmdParamForgeProject, true).
		Param(paramRepo, clitext.CmdParamForgeRepo, false)
}

func viewOfPulls(list sessionforge.PullList) pullListing {
	views := make([]statusView, 0, len(list.Items))
	for index := range list.Items {
		pull := list.Items[index]
		views = append(views, statusView{
			Number: pull.Ref().Number(),
			Title:  pull.Title(),
			URL:    pull.URL(),
			State:  clitext.PullRequestStateID(contracts.PullRequestOpen),
			Draft:  pull.Draft(),
			Head:   pull.Head().String(),
			Base:   pull.Base().String(),
			Author: pull.Author(),
		})
	}
	return pullListing{PullRequests: views, Truncated: list.Truncated}
}
