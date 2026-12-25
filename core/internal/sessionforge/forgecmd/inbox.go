package forgecmd

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
)

const (
	verbInbox = "inbox"
	verbFile  = "file"
)

type inboxView struct {
	Host            string      `json:"host"`
	Session         string      `json:"session"`
	Number          int         `json:"number"`
	URL             string      `json:"url"`
	Draft           bool        `json:"draft"`
	Merge           string      `json:"merge"`
	Checks          string      `json:"checks"`
	Author          string      `json:"author"`
	LatestReview    string      `json:"latestReview"`
	AwaitsUser      bool        `json:"awaitsUser"`
	Title           string      `json:"title"`
	HeadSHA         string      `json:"headSha,omitempty"`
	Mine            *bool       `json:"mine,omitempty"`
	ReviewRequested *bool       `json:"reviewRequested,omitempty"`
	Review          *reviewView `json:"review,omitempty"`
}

type fileView struct {
	Host    string `json:"host"`
	Session string `json:"session"`
	Path    string `json:"path"`
	Line    int    `json:"line"`
}

func (c commands) inbox(name naming) contracts.LeafNode {
	return contracts.Leaf(name(verbInbox), contracts.EffectRead, func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		waiting, err := c.Desk.Inbox(ctx, func(session string) bool { return c.Listed(ctx, session) })
		if err != nil {
			return contracts.Result{}, err
		}
		views := make([]inboxView, 0, len(waiting))
		for index := range waiting {
			views = append(views, viewOfWaiting(waiting[index]))
		}
		return cli.JSONText(views), nil
	}).Bound(c.Limit).Sessions(contracts.SessionAll).Role(contracts.RoleViewer).AcrossPersons(true)
}

func viewOfWaiting(waiting sessionforge.Waiting) inboxView {
	record := waiting.Session.PullRequest
	return inboxView{
		Host:            waiting.Session.Host,
		Session:         waiting.Session.Name,
		Number:          record.Number,
		URL:             record.URL,
		Draft:           record.Draft,
		Merge:           record.Merge.String(),
		Checks:          record.Checks.String(),
		Author:          record.Author,
		LatestReview:    string(record.LatestReview),
		AwaitsUser:      waiting.AwaitsUser,
		Title:           record.Title,
		HeadSHA:         record.HeadSHA,
		Mine:            waiting.Mine,
		ReviewRequested: waiting.ReviewRequested,
		Review:          viewOfReview(record.Review, record.HeadSHA),
	}
}

func (c commands) file(name naming) contracts.LeafNode {
	return c.onPull(name(verbFile), contracts.EffectRead, func(ctx context.Context, asked request) (contracts.Result, error) {
		place, err := c.Desk.File(ctx, asked.session, asked.Get(paramPath), asked.Get(paramLine))
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.JSONText(fileView{Host: place.Host, Session: place.Session, Path: place.Path, Line: place.Line}), nil
	}).Sessions(contracts.SessionAsks).Role(contracts.RoleMember).
		ValueParam(paramPath, clitext.CmdParamSessionPRPath, true).
		ValueParam(paramLine, clitext.CmdParamSessionPRLine, false)
}
