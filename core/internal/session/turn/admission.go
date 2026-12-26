package turn

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
)

func (e *Engine) admit(ctx context.Context, item backlog.Item) (*course, bool) {
	if item.Event.T != eventwire.EventInput {
		return e.follow(item.Event), true
	}
	e.needs.Voice.Answer(item.Origin)
	if !e.needs.KeepsAccess() {
		e.needs.Voice.Show(ctx, contracts.Event{T: eventwire.EventStatus, Text: e.needs.Tongue.Text(clitext.TurnMemberLeft, clitext.Params{clitext.ParamName: e.needs.Session})})
		e.needs.Backlog.Abandon(ctx, item)
		return nil, false
	}
	allowance := e.needs.Allowance()
	if allowance.Reason != 0 {
		e.tellPaused(ctx, allowance.Reason)
		e.needs.Backlog.RefuseTurn(ctx, item, allowance.Reason)
		return nil, false
	}
	if e.needs.SignIns.Await(ctx) != signinwait.Ready {
		e.needs.Backlog.Abandon(ctx, item)
		return nil, false
	}
	if !e.needs.Backlog.Accept(ctx, item) {
		return nil, false
	}
	return e.open(ctx, item, allowance), true
}

func (e *Engine) follow(event contracts.Event) *course {
	e.needs.Voice.Answer(contracts.Conversation{})
	event.SessionIncarnation = ""
	event.TurnID = ""
	if event.T == eventwire.EventPick {
		event.TurnID = e.needs.Identify()
	}
	event.Agent = ""
	e.needs.Signature.Pick(event.TurnID)
	return &course{Engine: e, event: event, recorded: e.needs.Book.Pick(event.TurnID)}
}

func (e *Engine) open(ctx context.Context, item backlog.Item, allowance Allowance) *course {
	event := item.Event
	if event.TurnID == "" {
		event.TurnID = e.needs.Identify()
	}
	e.needs.Signature.Open(event.TurnID)
	event = e.needs.Signature.Sign(event)
	e.slot.open(e.needs.Now().UTC())
	recorded := e.needs.Book.Open(ctx, record.Prompt{TurnID: event.TurnID, Origin: event.Origin, Exchange: item.Exchange, Text: event.Text})
	e.echo(ctx, event, item.Exchange.FromSession())
	return &course{Engine: e, event: event, recorded: recorded, ceiling: allowance.ceiling()}
}

func (e *Engine) echo(ctx context.Context, event contracts.Event, fromSession bool) {
	human := contracts.Event{T: eventwire.EventHuman, Who: event.Who, Origin: event.Origin, Text: event.Text, Delegated: event.Delegated, AuthorID: event.AuthorID, From: event.From}
	if fromSession {
		e.needs.Voice.Publish(human)
		return
	}
	e.needs.Voice.Show(ctx, human)
}

func (e *Engine) tellPaused(ctx context.Context, reason pause.Reason) {
	e.needs.Voice.Say(ctx, contracts.Event{T: eventwire.EventPaused, Text: reason.String()})
}
