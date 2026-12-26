package forgecmd

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
)

const (
	verbOpen           = "open"
	verbReady          = "ready"
	verbCommentLine    = "comment-line"
	verbApprove        = "approve"
	verbRequestChanges = "request-changes"
	verbMerge          = "merge"

	paramBase    = "base"
	paramDraft   = "draft"
	paramSide    = "side"
	paramConfirm = "confirm"
)

func (c commands) open(name naming) contracts.LeafNode {
	return c.writePull(name(verbOpen), func(ctx context.Context, asked request) (contracts.Result, error) {
		opened, err := c.Desk.Open(ctx, asked.session, sessionforge.Draft{
			Title: asked.Get(paramTitle),
			Body:  asked.Get(paramBody),
			Base:  asked.Get(paramBase),
			Draft: asked.Bool(paramDraft),
		})
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(c.say(asked.language, clitext.SessionPROpened, clitext.Params{
			clitext.ParamName:   asked.session,
			clitext.ParamNumber: opened.Ref.Number(),
			clitext.ParamURL:    opened.URL,
		}))
	}).
		ValueParam(paramTitle, clitext.CmdParamSessionPRTitle, true).
		ValueParam(paramBody, clitext.CmdParamSessionPRBody, false).
		ValueParam(paramBase, clitext.CmdParamSessionPRBase, false).
		Param(paramDraft, clitext.CmdParamSessionPRDraft, false)
}

func (c commands) ready(name naming) contracts.LeafNode {
	return c.writePull(name(verbReady), func(ctx context.Context, asked request) (contracts.Result, error) {
		number, err := c.Desk.Ready(ctx, asked.session)
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(c.numbered(asked.language, clitext.SessionPRMarkedReady, number))
	}).Reach(contracts.UIReachAll())
}

func (c commands) commentLine(name naming) contracts.LeafNode {
	return c.writePull(name(verbCommentLine), func(ctx context.Context, asked request) (contracts.Result, error) {
		placed, err := c.Desk.CommentLine(ctx, asked.session, sessionforge.LineNote{
			Path: asked.Get(paramPath),
			Line: asked.Get(paramLine),
			Side: asked.Get(paramSide),
			Body: asked.Get(paramBody),
		})
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(c.say(asked.language, clitext.SessionPRLineCommented, clitext.Params{
			clitext.ParamNumber: placed.Number,
			clitext.ParamPath:   placed.Path,
			clitext.ParamLine:   placed.Line,
		}))
	}).Reach(contracts.UIReachAll()).
		ValueParam(paramPath, clitext.CmdParamSessionPRPath, true).
		ValueParam(paramLine, clitext.CmdParamSessionPRLine, true).
		ValueParam(paramSide, clitext.CmdParamSessionPRSide, false).
		ValueParam(paramBody, clitext.CmdParamSessionPRLineBody, true)
}

func (c commands) approve(name naming) contracts.LeafNode {
	return c.decidePull(name(verbApprove), contracts.EffectSend, c.submit(contracts.ReviewVerdictApprove, clitext.SessionPRApproved)).
		ValueParam(paramBody, clitext.CmdParamSessionPRVerdictBody, false).
		ValueParam(paramConfirm, clitext.CmdParamSessionPRConfirm, true)
}

func (c commands) requestChanges(name naming) contracts.LeafNode {
	return c.decidePull(name(verbRequestChanges), contracts.EffectSend, c.submit(contracts.ReviewVerdictRequestChanges, clitext.SessionPRChangesRequested)).
		ValueParam(paramBody, clitext.CmdParamSessionPRVerdictBody, true).
		ValueParam(paramConfirm, clitext.CmdParamSessionPRConfirm, true)
}

func (c commands) submit(verdict contracts.ReviewVerdict, done clitext.Key) runner {
	return func(ctx context.Context, asked request) (contracts.Result, error) {
		number, err := c.Desk.Submit(ctx, asked.session, verdict, asked.Get(paramBody), asked.Get(paramConfirm))
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(c.numbered(asked.language, done, number))
	}
}

func (c commands) merge(name naming) contracts.LeafNode {
	return c.decidePull(name(verbMerge), contracts.EffectAdmin, func(ctx context.Context, asked request) (contracts.Result, error) {
		number, err := c.Desk.Merge(ctx, asked.session, asked.Get(paramConfirm))
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(c.numbered(asked.language, clitext.SessionPRMerged, number))
	}).ValueParam(paramConfirm, clitext.CmdParamSessionPRConfirm, true)
}
