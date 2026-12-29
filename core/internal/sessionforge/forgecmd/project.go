package forgecmd

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
)

const (
	verbProjectIssues = "issues"
	verbProjectPulls  = "pulls"

	paramProject = "project"
	paramRepo    = "repo"
)

type pullView struct {
	assignedView

	Number    int      `json:"number"`
	Title     string   `json:"title"`
	URL       string   `json:"url"`
	State     string   `json:"state"`
	Draft     bool     `json:"draft"`
	Head      string   `json:"head"`
	Base      string   `json:"base"`
	Author    string   `json:"author"`
	Checks    string   `json:"checks"`
	Labels    []string `json:"labels"`
	UpdatedAt string   `json:"updatedAt,omitempty"`
}

type assignedView struct {
	Assignees     []string `json:"assignees"`
	AssignedToYou *bool    `json:"assignedToYou,omitempty"`
}

type pullListing struct {
	PullRequests []pullView `json:"pullRequests"`
	Truncated    bool       `json:"truncated"`
	SentInFull   bool       `json:"sentInFull,omitempty"`
}

func (c commands) projectIssues(name naming) command.LeafNode {
	return c.onProject(name(verbProjectIssues), func(ctx context.Context, project, clone string) (any, error) {
		list, err := c.Desk.ProjectIssues(ctx, clone)
		return viewOfIssues(list, c.projectTemplate(project)), err
	})
}

func (c commands) projectPulls(name naming) command.LeafNode {
	return c.onProject(name(verbProjectPulls), func(ctx context.Context, _, clone string) (any, error) {
		list, err := c.Desk.ProjectPulls(ctx, clone)
		return viewOfPulls(list), err
	})
}

func (c commands) onProject(name command.Name, read func(ctx context.Context, project, clone string) (any, error)) command.LeafNode {
	return command.Leaf(name, contracts.EffectRead, func(ctx context.Context, input command.Input) (contracts.Result, error) {
		clone, err := c.Clone(ctx, input.Get(paramProject), input.Get(paramRepo))
		if err != nil {
			return contracts.Result{}, err
		}
		view, err := read(ctx, input.Get(paramProject), clone)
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
	views := make([]pullView, 0, len(list.Items))
	for index := range list.Items {
		pull := list.Items[index]
		views = append(views, pullView{
			Number:       pull.Ref().Number(),
			Title:        pull.Title(),
			URL:          pull.URL(),
			State:        clitext.PullRequestStateID(pull.State()),
			Draft:        pull.Draft(),
			Head:         pull.Head().String(),
			Base:         pull.Base().String(),
			Author:       pull.Author(),
			Checks:       pull.Checks().String(),
			Labels:       listed(pull.Labels()),
			UpdatedAt:    stampOf(pull.UpdatedAt()),
			assignedView: assignedOf(pull.Assignees(), list.Viewer),
		})
	}
	return pullListing{PullRequests: views, Truncated: list.Truncated, SentInFull: list.SentInFull}
}

func listed(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func stampOf(moment time.Time) string {
	if moment.IsZero() {
		return ""
	}
	return moment.UTC().Format(time.RFC3339)
}

func assignedOf(assignees []forge.Actor, viewer string) assignedView {
	view := assignedView{Assignees: make([]string, 0, len(assignees))}
	for _, assignee := range assignees {
		view.Assignees = append(view.Assignees, assignee.Login)
	}
	if viewer == "" {
		return view
	}
	mine := slices.ContainsFunc(view.Assignees, func(login string) bool {
		return sessionforge.SameAccount(login, viewer)
	})
	view.AssignedToYou = &mine
	return view
}
