package turn

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/session/readledger"
)

const interruptPatience = 2 * time.Second

// Submit puts a message a person or another session sent in the backlog. read, when the message was read in a salon, settles once a turn takes it.
func (e *Engine) Submit(ctx context.Context, inbound contracts.Inbound, sent exchange.Exchange, read *readledger.Entry) error {
	e.needs.Book.Heard(inbound.AuthorID)
	return e.needs.Backlog.Submit(ctx, backlog.Item{
		Event: contracts.Event{
			T:           eventwire.EventInput,
			Who:         inbound.Author,
			Origin:      inbound.Conversation.Gateway,
			Text:        inbound.Text,
			Attachments: e.attachmentsOf(ctx, inbound),
			Turn:        e.turnOf(ctx, inbound, sent),
			AuthorID:    gatewayAuthor(inbound, sent),
			From:        sent.From,
		},
		Origin:   inbound.Conversation,
		Exchange: sent,
		Read:     read,
	})
}

func (e *Engine) turnOf(ctx context.Context, inbound contracts.Inbound, sent exchange.Exchange) *contracts.TurnContext {
	mentions := e.mentionsOf(ctx, inbound, sent)
	if inbound.Context == nil && len(mentions) == 0 {
		return nil
	}
	var turn contracts.TurnContext
	if inbound.Context != nil {
		turn = *inbound.Context
	}
	turn.Mentions = mentions
	return &turn
}

func (e *Engine) mentionsOf(ctx context.Context, inbound contracts.Inbound, sent exchange.Exchange) []contracts.TurnMention {
	if e.needs.Mentions == nil || sent.FromSession() {
		return nil
	}
	return e.needs.Mentions(ctx, inbound)
}

func gatewayAuthor(inbound contracts.Inbound, sent exchange.Exchange) string {
	if sent.FromSession() || inbound.AuthorID == authz.LocalPersonID {
		return ""
	}
	return inbound.AuthorID
}

func (e *Engine) attachmentsOf(ctx context.Context, inbound contracts.Inbound) []string {
	if len(inbound.Attachments) == 0 {
		return nil
	}
	return e.needs.Attachments(ctx, contracts.Message{
		ID:          string(inbound.MessageID),
		Content:     inbound.Text,
		AuthorID:    inbound.AuthorID,
		AuthorName:  inbound.Author,
		Attachments: inbound.Attachments,
	})
}

// Pick sends the choice of a menu.
func (e *Engine) Pick(value string) error {
	return e.needs.Backlog.Send(backlog.Item{Event: contracts.Event{T: eventwire.EventPick, Value: value}})
}

// Seed sends a task handed over by the host or by another session.
func (e *Engine) Seed(task string, handoff backlog.Handoff) error {
	return e.needs.Backlog.Send(backlog.HandedOver(task, e.needs.Identify(), handoff))
}

// Offer sends a task as Seed does, without telling the session when it cannot be taken.
func (e *Engine) Offer(task string, handoff backlog.Handoff) error {
	return e.needs.Backlog.Offer(backlog.HandedOver(task, e.needs.Identify(), handoff))
}

// Refuse tells the session that a task was not taken.
func (e *Engine) Refuse(task string, handoff backlog.Handoff) {
	e.needs.Backlog.Refuse(backlog.HandedOver(task, e.needs.Identify(), handoff))
}

// Interrupt stops the running turn and drops the kept ones. The messages that wait are given up only during a compaction.
func (e *Engine) Interrupt() {
	if e.needs.Compaction.Running() {
		e.needs.Backlog.CancelWaiting()
	}
	e.needs.Backlog.Interrupt()
	e.needs.SignIns.Interrupt()
	go e.needs.Link.Offer(contracts.Event{T: eventwire.EventInterrupt}, interruptPatience)
}
