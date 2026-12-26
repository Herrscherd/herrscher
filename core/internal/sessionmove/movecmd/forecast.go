package movecmd

import (
	"errors"
	"math"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
	"github.com/Herrscherd/herrscher/core/localized"
)

type forecastView struct {
	Session             string                   `json:"session"`
	Host                string                   `json:"host"`
	Possible            bool                     `json:"possible"`
	AfterTurn           bool                     `json:"afterTurn"`
	Reason              string                   `json:"reason,omitempty"`
	Message             string                   `json:"message,omitempty"`
	Uncommitted         *sessionmove.Uncommitted `json:"uncommitted,omitempty"`
	PendingApproval     bool                     `json:"pendingApproval,omitempty"`
	Agent               *relocation.Agent        `json:"agent,omitempty"`
	Awaited             *awaitedView             `json:"awaited,omitempty"`
	ResumesConversation bool                     `json:"resumesConversation,omitempty"`
}

type awaitedView struct {
	Session string `json:"session"`
	Seconds *int   `json:"seconds,omitempty"`
}

func awaitedOf(awaiting *relocation.Awaiting) *awaitedView {
	if awaiting == nil {
		return nil
	}
	view := awaitedView{Session: awaiting.Session}
	if awaiting.Estimated {
		seconds := int(math.Ceil(awaiting.Remaining.Seconds()))
		view.Seconds = &seconds
	}
	return &view
}

func (n Needs) forecast(request relocation.Request, forecast relocation.Forecast) contracts.Result {
	view := forecastView{
		Session:             request.Session,
		Host:                n.label(request.Host),
		Possible:            forecast.Refusal == nil,
		AfterTurn:           forecast.AfterTurn,
		Uncommitted:         forecast.Uncommitted,
		PendingApproval:     forecast.ApprovalPending,
		Agent:               forecast.Agent,
		Awaited:             awaitedOf(forecast.Awaited),
		ResumesConversation: forecast.Resumes,
	}
	if forecast.Refusal != nil {
		view.Reason = reasonKey(forecast.Refusal)
		view.Message = n.Explain(i18n.Resolve(n.Language(request.Session)), forecast.Refusal).Error()
	}
	return cli.Rendered(view, func(messages *clitext.Messages, lang i18n.Language) (string, error) {
		return view.text(messages.For(lang)), nil
	})
}

func (v forecastView) text(messages *clitext.Translator) string {
	if !v.Possible {
		return v.Message
	}
	params := clitext.Params{clitext.ParamName: v.Session, clitext.ParamHost: v.Host}
	if v.AfterTurn {
		return messages.Text(clitext.SessionMoveCheckDeferred, params)
	}
	return messages.Text(clitext.SessionMoveCheckPossible, params)
}

func reasonKey(refusal error) string {
	var keyed interface{ Key() localized.Key }
	if errors.As(refusal, &keyed) {
		return string(keyed.Key())
	}
	return ""
}
