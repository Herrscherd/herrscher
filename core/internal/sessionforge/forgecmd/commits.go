package forgecmd

import (
	"context"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
)

const (
	verbCommits = "commits"

	paramPage = "page"
)

type commitView struct {
	SHA    string `json:"sha"`
	Title  string `json:"title"`
	Author string `json:"author"`
	Date   string `json:"date,omitempty"`
}

type commitsView struct {
	Commits []commitView `json:"commits"`
	Next    string       `json:"next,omitempty"`
}

func (c commands) commits(name naming) command.LeafNode {
	return c.readPull(name(verbCommits), c.listCommits).Sessions(command.SessionAll).
		ValueParam(paramPage, clitext.CmdParamSessionPRPage, false).
		ValueParam(paramLimit, clitext.CmdParamSessionPRLimit, false)
}

func (c commands) listCommits(ctx context.Context, asked request) (contracts.Result, error) {
	commits, err := c.Desk.Commits(ctx, asked.session, forge.PageCursor(asked.Get(paramPage)), asked.Get(paramLimit))
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Rendered(viewOfCommits(commits.Page), func(*clitext.Messages, i18n.Language) (string, error) {
		return c.commitsText(asked.language, commits)
	}), nil
}

func (c commands) commitsText(language i18n.Language, commits sessionforge.Commits) (string, error) {
	page := commits.Page
	if len(page.Items) == 0 {
		return c.numbered(language, clitext.SessionPRCommitsEmpty, commits.Number)
	}
	lines := make([]string, 0, len(page.Items)+1)
	for _, commit := range page.Items {
		line, err := c.say(language, clitext.SessionPRCommit, clitext.Params{
			clitext.ParamSHA:    commit.SHA().String(),
			clitext.ParamDate:   commitDate(commit.Date()),
			clitext.ParamAuthor: commit.Author(),
			clitext.ParamTitle:  commit.Title(),
		})
		if err != nil {
			return "", err
		}
		lines = append(lines, line)
	}
	if page.Next != "" {
		next, err := c.say(language, clitext.SessionPRCommitsNext, clitext.Params{clitext.ParamPage: string(page.Next)})
		if err != nil {
			return "", err
		}
		lines = append(lines, next)
	}
	return strings.Join(lines, "\n"), nil
}

func viewOfCommits(page forge.Page[forge.PullRequestCommit]) commitsView {
	view := commitsView{Commits: make([]commitView, 0, len(page.Items)), Next: string(page.Next)}
	for _, commit := range page.Items {
		view.Commits = append(view.Commits, commitView{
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
