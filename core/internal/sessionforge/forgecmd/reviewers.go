package forgecmd

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
)

const verbReviewers = "reviewers"

type reviewerView struct {
	Account string `json:"account"`
	State   string `json:"state"`
	Stale   bool   `json:"stale"`
}

type reviewersView struct {
	Known     bool           `json:"known"`
	Reviewers []reviewerView `json:"reviewers"`
}

type unknownReviewersView struct {
	Known bool `json:"known"`
}

func (c commands) reviewers(name naming) command.LeafNode {
	return c.readPull(name(verbReviewers), c.listReviewers).Sessions(command.SessionAll)
}

func (c commands) listReviewers(ctx context.Context, asked request) (contracts.Result, error) {
	reviewers, err := c.Desk.Reviewers(ctx, asked.session)
	if err != nil {
		return contracts.Result{}, err
	}
	if !reviewers.Known {
		return cli.Rendered(unknownReviewersView{}, func(*clitext.Messages, i18n.Language) (string, error) {
			return c.numbered(asked.language, clitext.SessionPRReviewersUnknown, reviewers.Number)
		}), nil
	}
	return cli.Rendered(viewOfReviewers(reviewers.Items), func(*clitext.Messages, i18n.Language) (string, error) {
		return c.reviewersText(asked.language, reviewers)
	}), nil
}

func (c commands) reviewersText(language i18n.Language, reviewers sessionforge.Reviewers) (string, error) {
	if len(reviewers.Items) == 0 {
		return c.numbered(language, clitext.SessionPRReviewersEmpty, reviewers.Number)
	}
	lines := make([]string, 0, len(reviewers.Items))
	for _, reviewer := range reviewers.Items {
		var key clitext.Key = clitext.SessionPRReviewer
		if reviewer.Stale() {
			key = clitext.SessionPRReviewerStale
		}
		line, err := c.say(language, key, clitext.Params{
			clitext.ParamAccount: reviewer.Account(),
			clitext.ParamState:   reviewer.State().String(),
		})
		if err != nil {
			return "", err
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n"), nil
}

func viewOfReviewers(reviewers []forge.PullRequestReviewer) reviewersView {
	views := make([]reviewerView, 0, len(reviewers))
	for _, reviewer := range reviewers {
		views = append(views, reviewerView{Account: reviewer.Account(), State: reviewer.State().String(), Stale: reviewer.Stale()})
	}
	return reviewersView{Known: true, Reviewers: views}
}
