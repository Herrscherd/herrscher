package backlog

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/readledger"
)

const (
	authorSeed    = "seed"
	authorHandoff = "handoff"
)

// Item is one thing the session has to do: a message to answer, a pick to pass on, a compaction to run.
type Item struct {
	Event    contracts.Event
	Origin   contracts.Conversation
	Exchange exchange.Exchange
	Read     *readledger.Entry
	MustRun  bool

	interrupts uint64
	resumed    bool
	keptID     string
	keptRound  uint64
}

// Handoff says who hands a task over to a session.
type Handoff struct {
	Delegated bool
	Exchange  exchange.Exchange
}

// HandedOver is a task another session, or the host, gives to the session.
func HandedOver(task, turnID string, handoff Handoff) Item {
	return Item{
		Event:    contracts.Event{T: eventwire.EventInput, Who: authorHandoff, Text: task, TurnID: turnID, Delegated: handoff.Delegated, From: handoff.Exchange.From},
		Exchange: handoff.Exchange,
		MustRun:  true,
	}
}

// Seed is a task whose reply is awaited. From names the session that gives it, and is empty when a person does.
type Seed struct {
	Task   string
	TurnID string
	From   string
}

func (s Seed) item() Item {
	return Item{Event: contracts.Event{T: eventwire.EventInput, Who: authorSeed, Text: s.Task, TurnID: s.TurnID, From: s.From}, MustRun: true}
}

// Listed reports whether the item is shown among the waiting messages.
func (i Item) Listed() bool {
	return i.Event.T == eventwire.EventInput
}

// Guaranteed reports whether nobody may withdraw or edit the item.
func (i Item) Guaranteed() bool {
	return i.MustRun
}

// Resumed reports whether the item comes back from the kept turns.
func (i Item) Resumed() bool {
	return i.resumed
}

func (i Item) orchestrated() bool {
	return i.Event.Who == authorSeed || i.Event.Who == authorHandoff
}

func (i Item) kept() bool {
	return i.keptID != ""
}

func (i Item) released() Item {
	i.resumed = false
	i.keptID = ""
	i.keptRound = 0
	return i
}

func (i Item) abandoned() contracts.Event {
	return contracts.Event{T: eventwire.EventAbandoned, Who: i.Event.Who, Text: i.Event.Text, TurnID: i.Event.TurnID}
}

func keptItem(turn *parkedturns.Turn) Item {
	return Item{
		Event:  turn.Event,
		Origin: contracts.Conversation{Gateway: turn.OriginGateway, ID: turn.OriginID},
		keptID: turn.ID,
	}
}
