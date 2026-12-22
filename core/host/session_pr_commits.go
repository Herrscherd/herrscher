package host

import (
	"context"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const paramCursor = "cursor"

var errPRCommitsUnsupported = sessionPRError{clitext.SessionPRCommitsUnsupported}

type prCommitView struct {
	SHA    string `json:"sha"`
	Title  string `json:"title"`
	Author string `json:"author"`
	Date   string `json:"date,omitempty"`
}

type prCommitsView struct {
	Commits []prCommitView `json:"commits"`
	Next    string         `json:"next,omitempty"`
}

func (p sessionPRs) commitsLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRCommits), contracts.EffectRead, p.commits).Bound(sessionPRForgeLimit).Sessions(contracts.SessionAll).Role(contracts.RoleViewer).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramCursor, clitext.CmdParamSessionPRCursor, false).
		ValueParam(paramLimit, clitext.CmdParamSessionPRLimit, false)
}

func (p sessionPRs) commits(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, p.forgeLimit)
	defer cancel()
	target, err := p.target(ctx, input.Get(paramName), contracts.EffectRead)
	if err != nil {
		return contracts.Result{}, err
	}
	lister, ok := target.forge.(contracts.PullRequestCommitLister)
	if !ok {
		return contracts.Result{}, p.failure(target.language, errPRCommitsUnsupported)
	}
	limit, err := commitsLimit(input.Get(paramLimit))
	if err != nil {
		return contracts.Result{}, p.failure(target.language, err)
	}
	request := contracts.PageRequest{Cursor: contracts.PageCursor(input.Get(paramCursor)), Limit: limit}
	page, err := lister.PullRequestCommits(ctx, target.ref, request)
	if err != nil {
		return contracts.Result{}, p.failure(target.language, err)
	}
	if input.JSON {
		return cli.Data(marshalJSON(commitsView(page)))
	}
	return p.commitsText(target, page)
}

func commitsLimit(raw string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, nil
	}
	limit, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, contracts.ErrInvalidPageLimit
	}
	return limit, nil
}

func (p sessionPRs) commitsText(target prTarget, page contracts.Page[contracts.PullRequestCommit]) (contracts.Result, error) {
	if len(page.Items) == 0 {
		text, err := p.messages.Text(target.language, clitext.SessionPRCommitsEmpty, clitext.Params{clitext.ParamNumber: target.ref.Number()})
		return cli.Data(text, err)
	}
	lines := make([]string, 0, len(page.Items)+1)
	for _, commit := range page.Items {
		line, err := p.messages.Text(target.language, clitext.SessionPRCommit, clitext.Params{
			clitext.ParamSHA:    commit.SHA().String(),
			clitext.ParamDate:   commitDate(commit.Date()),
			clitext.ParamAuthor: escapeLine(commit.Author()),
			clitext.ParamTitle:  escapeLine(commit.Title()),
		})
		if err != nil {
			return contracts.Result{}, err
		}
		lines = append(lines, line)
	}
	if page.Next != "" {
		next, err := p.messages.Text(target.language, clitext.SessionPRCommitsNext, clitext.Params{clitext.ParamCursor: escapeLine(string(page.Next))})
		if err != nil {
			return contracts.Result{}, err
		}
		lines = append(lines, next)
	}
	return cli.Data(strings.Join(lines, "\n"), nil)
}

func commitsView(page contracts.Page[contracts.PullRequestCommit]) prCommitsView {
	view := prCommitsView{Commits: make([]prCommitView, 0, len(page.Items)), Next: string(page.Next)}
	for _, commit := range page.Items {
		view.Commits = append(view.Commits, prCommitView{
			SHA:    commit.SHA().String(),
			Title:  commit.Title(),
			Author: commit.Author(),
			Date:   commitDate(commit.Date()),
		})
	}
	return view
}

func commitDate(date time.Time) string {
	if date.IsZero() {
		return ""
	}
	return date.Format(time.RFC3339)
}
