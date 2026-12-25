package host

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/readledger"
)

func (d *sessionDriver) Pick(value string) bool {
	return d.backlog.Send(backlog.Item{Event: contracts.Event{T: eventwire.EventPick, Value: value}}) == nil
}

func (d *sessionDriver) RefuseSeed(task string, handoff backlog.Handoff) {
	d.backlog.Refuse(backlog.HandedOver(task, newTurnID(), handoff))
}

const interruptSendTimeout = 2 * time.Second

func (d *sessionDriver) Interrupt() {
	if d.compaction.Running() {
		d.backlog.CancelWaiting()
	}
	d.backlog.Interrupt()
	d.signIns.Interrupt()
	go d.link.Offer(contracts.Event{T: eventwire.EventInterrupt}, interruptSendTimeout)
}

func (d *sessionDriver) emitPaused(ctx context.Context, reason pause.Reason) {
	d.voice.Say(ctx, contracts.Event{T: eventwire.EventPaused, Text: reason.String()})
}

func (d *sessionDriver) Seed(task string) bool {
	return d.SeedFrom(task, backlog.Handoff{})
}

func (d *sessionDriver) SeedFrom(task string, handoff backlog.Handoff) bool {
	return d.backlog.Send(backlog.HandedOver(task, newTurnID(), handoff)) == nil
}

func (d *sessionDriver) SeedAttempt(task string, handoff backlog.Handoff) bool {
	return d.backlog.Offer(backlog.HandedOver(task, newTurnID(), handoff)) == nil
}

func (d *sessionDriver) SeedAndWait(ctx context.Context, task string) (string, error) {
	return d.backlog.Ask(ctx, task, newTurnID())
}

func (d *sessionDriver) run(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	defer d.delivery.Stop(ctx)
	defer cancel()
	d.salons.Start(ctx)
	d.delivery.Start(ctx)
	d.pump(ctx)
}

func (d *sessionDriver) submit(ctx context.Context, inbound contracts.Inbound, sent exchange.Exchange) error {
	return d.submitRead(ctx, inbound, sent, nil)
}

func (d *sessionDriver) submitRead(ctx context.Context, inbound contracts.Inbound, sent exchange.Exchange, read *readledger.Entry) error {
	d.book.Heard(inbound.AuthorID)
	atts := d.resolveAttachments(ctx, contracts.Message{
		ID:          string(inbound.MessageID),
		Content:     inbound.Text,
		AuthorID:    inbound.AuthorID,
		AuthorName:  inbound.Author,
		Attachments: inbound.Attachments,
	})
	return d.backlog.Submit(ctx, backlog.Item{
		Event:    contracts.Event{T: eventwire.EventInput, Who: inbound.Author, Origin: inbound.Conversation.Gateway, Text: inbound.Text, Attachments: atts, Turn: inbound.Context},
		Origin:   inbound.Conversation,
		Exchange: sent,
		Read:     read,
	})
}
