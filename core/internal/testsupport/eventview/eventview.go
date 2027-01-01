// Package eventview projects event bodies onto flat, comparable views for tests.
package eventview

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/timeline"
)

// View is the flat, comparable projection of an event body used by tests.
type View struct {
	contracts.Spend

	Type        contracts.EventType
	Text        string
	Who         string
	Origin      string
	From        string
	AuthorID    string
	Attachments []string
	Delegated   bool
	MessageID   string
	Project     string
	Notice      *contracts.Notice
	ToolCall    contracts.ToolCall
	Outcome     contracts.TurnOutcome
	Injected    []contracts.InjectedPart
	Resume      string
	Summary     *contracts.TurnSummary
	Done        bool
	Code        int
	Op          contracts.QueueOp
}

// Of projects an event onto a View.
func Of(event contracts.Event) View {
	if event.Body == nil {
		return View{}
	}
	view := View{Type: event.Body.Type(), Text: timeline.TextOf(event.Body), Project: timeline.ProjectOf(event.Body)}
	view.Spend, _ = timeline.SpendOf(event.Body)
	if call, has := timeline.ToolCallOf(event.Body); has {
		view.ToolCall = call
	}
	if notice, has := timeline.NoticeOf(event.Body); has {
		view.Notice = &notice
	}
	switch body := event.Body.(type) {
	case contracts.InputEvent:
		view.Who, view.Origin, view.From, view.AuthorID, view.Attachments, view.Delegated = body.Who, body.Origin, body.From, body.AuthorID, body.Attachments, body.Delegated
	case contracts.HumanEvent:
		view.Who, view.Origin, view.From, view.AuthorID, view.Delegated, view.MessageID = body.Who, body.Origin, body.From, body.AuthorID, body.Delegated, body.MessageID
	case contracts.AbandonedEvent:
		view.Who, view.MessageID = body.Who, body.MessageID
	case contracts.ReplyEvent:
		view.Outcome, view.Injected, view.Resume, view.Summary, view.Done = body.Outcome, body.Injected, body.Resume, body.Summary, true
	case contracts.BackendNoticeEvent:
		view.Code = body.Code
	case contracts.QueueEvent:
		view.MessageID, view.Op = body.MessageID, body.Op
	}
	return view
}

// BodyAs returns body as Kind, or the zero Kind when body is another kind.
func BodyAs[Kind contracts.EventBody](body contracts.EventBody) Kind {
	value, isKind := body.(Kind)
	if !isKind {
		var zero Kind
		return zero
	}
	return value
}
