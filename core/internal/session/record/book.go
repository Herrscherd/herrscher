// Package record keeps what the turns of a session leave behind them: the lines of its transcript, what each turn spent, the trace of its run and the mark that tells a restart which turn was cut.
package record

import (
	"context"
	"log/slog"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/timeline"
)

// Marks keeps how far the turns of a session went. Interrupted and Finished carry the token that resumes the conversation of the agent, empty when the agent gave none.
type Marks interface {
	Opened(ctx context.Context, turnID, text string)
	Finished(turnID, token string)
	Completed(turnID string, fromSession bool)
	Failed(turnID string)
	Interrupted(turnID, token string)
	Settled(turnID string)
}

// Model is the model a session runs on, and what a turn costs with it.
type Model struct {
	Vendor string
	Name   string
	Price  func(contracts.Spend) float64
}

func (m Model) cost(spend contracts.Spend) float64 {
	if m.Price == nil {
		return spend.Cost
	}
	return m.Price(spend)
}

// Spent is what a turn consumed, as its last event reports it.
type Spent struct {
	At    time.Time
	Model string
	Reply contracts.ReplyEvent
	Calls []timeline.Call
}

// Trace is the run of a turn, from its start to its end. Event is zero when the turn was abandoned.
type Trace struct {
	Vendor    string
	Model     string
	Started   time.Time
	Ended     time.Time
	Abandoned bool
	Event     contracts.ReplyEvent
	Calls     []timeline.Call
}

// Needs is what a Book writes through. Every function but Now and Log may be nil: nothing is kept there.
type Needs struct {
	Model       func() Model
	Marks       Marks
	Write       func(Line) error
	Spend       func(context.Context, Spent)
	Trace       func(context.Context, Trace)
	Participant func(personID string)
	Now         func() time.Time
	Log         *slog.Logger
}

// Book is the record of one session.
type Book struct {
	needs Needs

	mu    sync.Mutex
	heard map[string]bool
}

// New opens the record of a session.
func New(needs Needs) *Book {
	if needs.Model == nil {
		needs.Model = func() Model { return Model{} }
	}
	if needs.Marks == nil {
		needs.Marks = noMarks{}
	}
	if needs.Write == nil {
		needs.Write = func(Line) error { return nil }
	}
	if needs.Spend == nil {
		needs.Spend = func(context.Context, Spent) {}
	}
	if needs.Participant == nil {
		needs.Participant = func(string) {}
	}
	return &Book{needs: needs, heard: make(map[string]bool)}
}

// Heard notes that a person spoke in the session. A person already heard, or without an identity, is not noted again.
func (b *Book) Heard(personID string) {
	if personID == "" {
		return
	}
	b.mu.Lock()
	known := b.heard[personID]
	b.heard[personID] = true
	b.mu.Unlock()
	if !known {
		b.needs.Participant(personID)
	}
}

// Prompt is the message that opens a turn.
type Prompt struct {
	TurnID      string
	Origin      string
	Exchange    exchange.Exchange
	Text        string
	FromSession bool
}

// Open marks the turn a message opens and writes the message in the transcript.
func (b *Book) Open(ctx context.Context, prompt Prompt) *Turn {
	b.needs.Marks.Opened(ctx, prompt.TurnID, prompt.Text)
	turn := b.Pick(prompt.TurnID)
	turn.prompted = true
	turn.fromSession = prompt.FromSession
	err := turn.keep(Line{Speaker: Person, Origin: prompt.Origin, Exchange: prompt.Exchange, Text: prompt.Text}, prompt.Text)
	obs.LogCleanupTo(b.needs.Log, err)
	return turn
}

// Pick follows the turn a choice in a menu opens: it has no message, so nothing is marked nor written before the agent answers.
func (b *Book) Pick(turnID string) *Turn {
	return &Turn{book: b, id: turnID, began: b.needs.Now()}
}

type noMarks struct{}

func (noMarks) Opened(context.Context, string, string) {}
func (noMarks) Finished(string, string)                {}
func (noMarks) Failed(string)                          {}
func (noMarks) Interrupted(string, string)             {}
func (noMarks) Completed(string, bool)                 {}
func (noMarks) Settled(string)                         {}
