package forgecmd

import (
	"context"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const (
	verbComments = "comments"
	verbReply    = "reply"
	verbResolve  = "resolve"

	paramThread = "thread"
)

// ThreadView is one review thread as the session commands show it.
type ThreadView struct {
	ID       string        `json:"id"`
	Path     string        `json:"path"`
	Line     int           `json:"line"`
	Resolved bool          `json:"resolved"`
	Comments []CommentView `json:"comments"`
}

// CommentView is one comment of a review thread.
type CommentView struct {
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
	Reviewer  bool      `json:"reviewer"`
	Mine      *bool     `json:"mine,omitempty"`
}

func (c commands) threads(name naming) contracts.LeafNode {
	return c.readPull(name(verbComments), c.listThreads).Sessions(contracts.SessionAll)
}

func (c commands) reply(name naming) contracts.LeafNode {
	return c.writePull(name(verbReply), func(ctx context.Context, asked request) (contracts.Result, error) {
		number, err := c.Desk.Reply(ctx, asked.session, asked.Get(paramThread), asked.Get(paramBody))
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(c.numbered(asked.language, clitext.SessionPRReplied, number))
	}).
		ValueParam(paramThread, clitext.CmdParamSessionPRThread, true).
		ValueParam(paramBody, clitext.CmdParamSessionPRReplyBody, true)
}

func (c commands) resolve(name naming) contracts.LeafNode {
	return c.writePull(name(verbResolve), func(ctx context.Context, asked request) (contracts.Result, error) {
		number, err := c.Desk.Resolve(ctx, asked.session, asked.Get(paramThread))
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(c.numbered(asked.language, clitext.SessionPRThreadResolved, number))
	}).Reach(contracts.UIReachAll()).
		ValueParam(paramThread, clitext.CmdParamSessionPRThread, true)
}

func (c commands) listThreads(ctx context.Context, asked request) (contracts.Result, error) {
	threads, err := c.Desk.Threads(ctx, asked.session)
	if err != nil {
		return contracts.Result{}, err
	}
	trust := c.Trust()
	views := make([]ThreadView, 0, len(threads.Items))
	for _, thread := range threads.Items {
		views = append(views, viewOfThread(thread, trust, threads.Viewer))
	}
	return cli.Rendered(views, func(*clitext.Messages, i18n.Language) (string, error) {
		return c.threadsText(asked.language, threads)
	}), nil
}

func viewOfThread(thread contracts.ReviewThread, trust reviewloop.Trust, viewer string) ThreadView {
	view := ThreadView{ID: thread.ID, Path: thread.Path, Line: thread.Line, Resolved: thread.Resolved, Comments: make([]CommentView, 0, len(thread.Comments))}
	for _, comment := range thread.Comments {
		view.Comments = append(view.Comments, CommentView{Author: comment.Author.Login, Body: comment.Body, CreatedAt: comment.CreatedAt, Reviewer: trust.Trusts(comment), Mine: mineComment(comment, viewer)})
	}
	return view
}

func mineComment(comment contracts.ReviewComment, viewer string) *bool {
	if viewer == "" {
		return nil
	}
	mine := sessionforge.SameAccount(comment.Author.Login, viewer)
	return &mine
}

func (c commands) threadsText(language i18n.Language, threads sessionforge.Threads) (string, error) {
	if len(threads.Items) == 0 {
		return c.numbered(language, clitext.SessionPRCommentsEmpty, threads.Number)
	}
	blocks := make([]string, 0, len(threads.Items))
	for _, thread := range threads.Items {
		block, err := c.threadText(language, thread)
		if err != nil {
			return "", err
		}
		blocks = append(blocks, block)
	}
	return strings.Join(blocks, "\n"), nil
}

func (c commands) threadText(language i18n.Language, thread contracts.ReviewThread) (string, error) {
	var resolution clitext.Key = clitext.SessionPRUnresolved
	if thread.Resolved {
		resolution = clitext.SessionPRResolved
	}
	word, err := c.say(language, resolution, nil)
	if err != nil {
		return "", err
	}
	header, err := c.say(language, clitext.SessionPRThread, clitext.Params{
		clitext.ParamPath:       thread.Path,
		clitext.ParamLine:       thread.Line,
		clitext.ParamResolution: word,
	})
	if err != nil {
		return "", err
	}
	lines := []string{header}
	for _, comment := range thread.Comments {
		line, err := c.Messages.Text(language, clitext.SessionPRComment, clitext.Params{
			clitext.ParamAuthor: termpaint.Escape(comment.Author.Login).String(),
			clitext.ParamBody:   remoteBody(comment.Body),
		})
		if err != nil {
			return "", err
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n"), nil
}
