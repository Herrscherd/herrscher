package forgecmd

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
)

const (
	verbReview  = "review"
	verbVerdict = "verdict"

	paramAgent   = "agent"
	paramVerdict = "verdict"
	paramSummary = "summary"
	paramAxes    = "axes"
)

type reviewView struct {
	Session string              `json:"session"`
	Agent   string              `json:"agent"`
	Commit  string              `json:"commit"`
	State   string              `json:"state"`
	Summary string              `json:"summary,omitempty"`
	Remarks *int                `json:"remarks,omitempty"`
	Axes    []forge.AxisRemarks `json:"axes,omitempty"`
	At      time.Time           `json:"at"`
	Stale   bool                `json:"stale"`
}

func (c commands) review(name naming) command.LeafNode {
	return c.decidePull(name(verbReview), contracts.EffectSend, func(ctx context.Context, asked request) (contracts.Result, error) {
		started, err := c.Desk.RequestReview(ctx, asked.session, asked.Get(paramAgent), c.Delegate)
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(c.say(asked.language, clitext.SessionPRReviewStarted, clitext.Params{
			clitext.ParamName:   started.Reviewer,
			clitext.ParamNumber: started.Number,
		}))
	}).Bound(c.SpawnLimit).ValueParam(paramAgent, clitext.CmdParamSessionPRReviewAgent, true)
}

func (c commands) verdict(name naming) command.LeafNode {
	return c.writePull(name(verbVerdict), c.recordVerdict).Sessions(command.SessionOwn).
		ValueParam(paramVerdict, clitext.CmdParamSessionPRVerdict, true).
		ValueParam(paramHead, clitext.CmdParamSessionPRHead, true).
		ValueParam(paramSummary, clitext.CmdParamSessionPRSummary, true).
		ValueParam(paramAxes, clitext.CmdParamSessionPRAxes, false)
}

func (c commands) recordVerdict(ctx context.Context, asked request) (contracts.Result, error) {
	number, decided, err := c.Desk.RecordVerdict(authz.PrincipalFrom(ctx).Session, asked.session, sessionforge.AgentVerdict{
		Head:    asked.Get(paramHead),
		Verdict: asked.Get(paramVerdict),
		Summary: asked.Get(paramSummary),
		Axes:    asked.Get(paramAxes),
	})
	if err != nil {
		return contracts.Result{}, err
	}
	word, err := c.reviewWord(asked.language, decided)
	if err != nil {
		return contracts.Result{}, err
	}
	if number == 0 {
		return cli.Data(c.say(asked.language, clitext.SessionPRVerdictRecordedBeforePR, clitext.Params{clitext.ParamState: word}))
	}
	return cli.Data(c.say(asked.language, clitext.SessionPRVerdictRecorded, clitext.Params{
		clitext.ParamNumber: number,
		clitext.ParamState:  word,
	}))
}

func viewOfReview(review *forge.AgentReview, head string) *reviewView {
	if review == nil {
		return nil
	}
	view := &reviewView{
		Session: review.Session,
		Agent:   review.Agent,
		Commit:  review.Commit,
		State:   review.State.String(),
		Summary: review.Summary,
		At:      review.At,
		Stale:   review.Stale(head),
	}
	if review.Axes != nil {
		remarks := forge.TotalRemarks(review.Axes)
		view.Remarks = &remarks
		view.Axes = review.Axes
	}
	return view
}

func (c commands) withReview(language i18n.Language, text string, review *forge.AgentReview, head string) (string, error) {
	if review == nil {
		return text, nil
	}
	line, err := c.reviewLine(language, review)
	if err != nil {
		return "", err
	}
	text += "\n" + line
	if !review.Stale(head) {
		return text, nil
	}
	stale, err := c.say(language, clitext.SessionPRReviewStale, clitext.Params{clitext.ParamHead: review.Commit, clitext.ParamLive: head})
	if err != nil {
		return "", err
	}
	return text + "\n" + stale, nil
}

func (c commands) reviewLine(language i18n.Language, review *forge.AgentReview) (string, error) {
	word, err := c.reviewWord(language, review.State)
	if err != nil {
		return "", err
	}
	params := clitext.Params{clitext.ParamState: word, clitext.ParamHead: review.Commit}
	if review.Summary == "" {
		return c.say(language, clitext.SessionPRReviewLine, params)
	}
	params[clitext.ParamSummary] = clitext.WithoutTags(review.Summary)
	return c.say(language, clitext.SessionPRReviewLineSummary, params)
}
