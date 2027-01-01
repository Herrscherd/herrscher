package record

import (
	"context"
	"errors"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/timeline"
)

// Turn is the record of one turn. The goroutine that runs the turn is the only one that uses it.
type Turn struct {
	book        *Book
	id          string
	prompted    bool
	fromSession bool
	began       time.Time
	traced      Model
	model       Model
	calls       timeline.Recorder
	prompt      int
}

// Begin notes that the turn is handed to the agent.
func (t *Turn) Begin() {
	t.began = t.book.needs.Now()
	if t.book.needs.Trace != nil {
		t.traced = t.book.needs.Model()
	}
}

// Observe follows an event of the turn that is not its last one.
func (t *Turn) Observe(event contracts.Event) {
	t.follow(event)
	spend, _ := timeline.SpendOf(event.Body)
	if size := promptSize(spend); size > 0 {
		t.prompt = size
	}
}

// End closes the run of the turn on its last event, and returns that event with its cost.
func (t *Turn) End(ctx context.Context, reply contracts.ReplyEvent) contracts.ReplyEvent {
	t.trace(ctx, Trace{Event: reply})
	if t.prompt == 0 {
		t.prompt = promptSize(reply.Spend)
	}
	t.model = t.book.needs.Model()
	reply.Cost = t.model.cost(reply.Spend)
	if reply.Outcome == contracts.TurnInterrupted {
		t.book.needs.Marks.Interrupted(t.id, reply.Resume)
	} else {
		t.book.needs.Marks.Finished(t.id, reply.Resume)
	}
	if reply.Outcome == contracts.TurnFailed {
		t.book.needs.Marks.Failed(t.id)
	}
	if reply.Outcome != contracts.TurnFailed && reply.Outcome != contracts.TurnInterrupted {
		t.book.needs.Marks.Completed(t.id, t.fromSession)
	}
	t.follow(contracts.Event{Body: reply})
	return reply
}

// Context is the size of the last prompt the agent sent in the turn.
func (t *Turn) Context() int {
	return t.prompt
}

// Reply keeps the last event of the turn, what it spent and the text the conversations saw. The turn is settled once the transcript holds it.
func (t *Turn) Reply(ctx context.Context, reply contracts.ReplyEvent, shown string) {
	calls := t.calls.Calls()
	t.book.needs.Spend(ctx, Spent{At: t.book.needs.Now().UTC(), Model: t.model.Name, Reply: reply, Calls: calls})
	err := t.keep(Line{
		Speaker:  Agent,
		Text:     reply.Text,
		Cost:     reply.Cost,
		Tokens:   Tokens{In: reply.TokensIn, Out: reply.Tokens, CacheRead: reply.CacheRead, CacheCreate: reply.CacheCreate, Context: t.prompt},
		Took:     t.book.needs.Now().Sub(t.began),
		Calls:    calls,
		Injected: reply.Injected,
	}, shown)
	if err == nil && reply.Outcome == contracts.TurnInterrupted {
		err = t.interrupt()
	}
	if err == nil {
		t.book.needs.Marks.Settled(t.id)
	}
}

// Abandon closes a turn the agent will not answer. When the session itself stops, the mark stays so that a restart tells the turn was cut.
func (t *Turn) Abandon(ctx context.Context) {
	t.trace(ctx, Trace{Abandoned: true})
	if t.prompted && ctx.Err() == nil && t.interrupt() == nil {
		t.book.needs.Marks.Settled(t.id)
	}
}

func (t *Turn) trace(ctx context.Context, run Trace) {
	if t.book.needs.Trace == nil {
		return
	}
	run.Vendor, run.Model = t.traced.Vendor, t.traced.Name
	run.Started, run.Ended = t.began, t.book.needs.Now()
	run.Calls = t.calls.Calls()
	t.book.needs.Trace(ctx, run)
}

func (t *Turn) follow(event contracts.Event) {
	if _, _, err := t.calls.Apply(event); errors.Is(err, timeline.ErrFull) {
		t.book.needs.Log.Warn("turn tool calls past the bound are not kept", "bound", timeline.MaxCalls)
	}
}

func (t *Turn) interrupt() error {
	return t.book.needs.Write(Interruption(t.id, t.book.needs.Now().UTC()))
}

func (t *Turn) keep(line Line, shown string) error {
	if shown != line.Text {
		line.Displayed = shown
	}
	if !line.says() {
		return nil
	}
	line.At, line.TurnID = t.book.needs.Now().UTC(), t.id
	return t.book.needs.Write(line)
}

func promptSize(spend contracts.Spend) int {
	return spend.TokensIn + spend.CacheRead + spend.CacheCreate
}
