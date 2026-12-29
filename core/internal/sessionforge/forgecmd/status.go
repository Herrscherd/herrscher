package forgecmd

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
)

const (
	verbStatus = "status"
	verbShow   = "show"
)

type statusView struct {
	Number     int         `json:"number"`
	Title      string      `json:"title"`
	URL        string      `json:"url"`
	State      string      `json:"state"`
	Draft      bool        `json:"draft"`
	Merge      string      `json:"merge"`
	Head       string      `json:"head"`
	Base       string      `json:"base"`
	HeadSHA    string      `json:"headSha"`
	Unrecorded bool        `json:"unrecorded,omitempty"`
	Author     string      `json:"author,omitempty"`
	Review     *reviewView `json:"review,omitempty"`
}

type unrecordedView struct {
	Recorded bool `json:"recorded"`
}

type recordedView struct {
	Recorded     bool                 `json:"recorded"`
	Number       int                  `json:"number"`
	Title        string               `json:"title"`
	URL          string               `json:"url"`
	State        string               `json:"state"`
	Draft        bool                 `json:"draft"`
	Merge        string               `json:"merge"`
	Checks       string               `json:"checks"`
	HeadSHA      string               `json:"headSha,omitempty"`
	Added        *int                 `json:"added,omitempty"`
	Removed      *int                 `json:"removed,omitempty"`
	Revision     string               `json:"revision"`
	LatestReview string               `json:"latestReview"`
	Review       *reviewView          `json:"review,omitempty"`
	Reviewers    *[]shownReviewerView `json:"reviewers,omitempty"`
}

type shownReviewerView struct {
	reviewerView

	Self *bool `json:"self,omitempty"`
}

func (c commands) status(name naming) command.LeafNode {
	return c.readPull(name(verbStatus), c.readStatus).Sessions(command.SessionAll)
}

func (c commands) show(name naming) command.LeafNode {
	return c.readPull(name(verbShow), c.showRecorded)
}

func (c commands) readStatus(ctx context.Context, asked request) (contracts.Result, error) {
	status, err := c.Desk.Status(ctx, asked.session)
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Rendered(viewOfStatus(status), func(*clitext.Messages, i18n.Language) (string, error) {
		return c.statusText(asked, status)
	}), nil
}

func viewOfStatus(status sessionforge.Status) statusView {
	pull := status.Pull
	return statusView{
		Number:     status.Number,
		Title:      pull.Title,
		URL:        pull.URL,
		State:      clitext.PullRequestStateID(pull.State),
		Draft:      pull.Draft,
		Merge:      pull.Merge.String(),
		Head:       pull.Head,
		Author:     pull.Author.Login,
		Base:       pull.Base,
		HeadSHA:    pull.HeadSHA.String(),
		Unrecorded: status.Unrecorded,
		Review:     viewOfReview(status.Review, pull.HeadSHA.String()),
	}
}

func (c commands) statusText(asked request, status sessionforge.Status) (string, error) {
	pull := status.Pull
	text, err := c.pullText(asked.language, clitext.SessionPRStatus, pull.State, pull.Merge, clitext.Params{
		clitext.ParamNumber: status.Number,
		clitext.ParamTitle:  pull.Title,
		clitext.ParamHead:   pull.Head,
		clitext.ParamBase:   pull.Base,
		clitext.ParamURL:    pull.URL,
	})
	if err != nil {
		return "", err
	}
	text, err = c.withReview(asked.language, text, status.Review, pull.HeadSHA.String())
	if err != nil || !status.Unrecorded {
		return text, err
	}
	notice, err := c.say(asked.language, clitext.SessionPRRefreshUnrecorded, clitext.Params{
		clitext.ParamName:   asked.session,
		clitext.ParamNumber: status.Number,
	})
	if err != nil {
		return "", err
	}
	return text + "\n" + notice, nil
}

func (c commands) pullText(language i18n.Language, key clitext.Key, state contracts.PullRequestState, merge forge.MergeState, params clitext.Params) (string, error) {
	stateText, err := c.stateWord(language, state)
	if err != nil {
		return "", err
	}
	mergeText, err := c.mergeWord(language, merge)
	if err != nil {
		return "", err
	}
	params[clitext.ParamState] = stateText
	params[clitext.ParamMerge] = mergeText
	return c.say(language, key, params)
}

func (c commands) showRecorded(ctx context.Context, asked request) (contracts.Result, error) {
	shown, err := c.Desk.Show(ctx, asked.session)
	if err != nil {
		return contracts.Result{}, err
	}
	record := shown.Record
	if record.Number == 0 {
		return cli.Rendered(unrecordedView{}, func(*clitext.Messages, i18n.Language) (string, error) {
			return c.say(asked.language, clitext.SessionPRNoneRecorded, clitext.Params{clitext.ParamName: asked.session})
		}), nil
	}
	return cli.Rendered(viewOfRecord(shown), func(*clitext.Messages, i18n.Language) (string, error) {
		text, textErr := c.pullText(asked.language, clitext.SessionPRShow, record.State, record.Merge, clitext.Params{
			clitext.ParamNumber: record.Number,
			clitext.ParamURL:    record.URL,
		})
		if textErr != nil {
			return "", textErr
		}
		return c.withReview(asked.language, text, record.Review, record.HeadSHA)
	}), nil
}

func viewOfRecord(shown sessionforge.Shown) recordedView {
	record := shown.Record
	return recordedView{
		Recorded:     true,
		Number:       record.Number,
		Title:        record.Title,
		URL:          record.URL,
		State:        clitext.PullRequestStateID(record.State),
		Draft:        record.Draft,
		Merge:        record.Merge.String(),
		Checks:       record.Checks.String(),
		HeadSHA:      record.HeadSHA,
		Added:        record.Added,
		Removed:      record.Removed,
		Revision:     string(record.Revision),
		LatestReview: string(record.LatestReview),
		Review:       viewOfReview(record.Review, record.HeadSHA),
		Reviewers:    viewOfShownReviewers(shown),
	}
}

func viewOfShownReviewers(shown sessionforge.Shown) *[]shownReviewerView {
	if !shown.Reviewers.Known {
		return nil
	}
	views := make([]shownReviewerView, 0, len(shown.Reviewers.Reviewers))
	for _, reviewer := range shown.Reviewers.Reviewers {
		views = append(views, shownReviewerView{
			reviewerView: reviewerView{Account: reviewer.Account, State: reviewer.State.String(), Stale: reviewer.Stale},
			Self:         selfOf(reviewer.Account, shown.Viewer),
		})
	}
	return &views
}

func selfOf(account, viewer string) *bool {
	if viewer == "" {
		return nil
	}
	self := sessionforge.SameAccount(account, viewer)
	return &self
}
