package host

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/readledger"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func (d *sessionDriver) Pick(value string) bool {
	return d.enqueue(queued{ev: contracts.Event{T: eventwire.EventPick, Value: value}}) == nil
}

func (d *sessionDriver) enqueueAttempt(item queued) error {
	item.interrupts = d.interrupts.Load()
	return d.queue.Push(nil, item, time.After(d.enqueueTimeout))
}

func (d *sessionDriver) enqueue(item queued) error {
	err := d.enqueueAttempt(item)
	if err != nil {
		d.announceRefused(item)
	}
	return err
}

func (d *sessionDriver) announceRefused(item queued) {
	if item.ev.T == eventwire.EventInput {
		d.publish(d.signature.Own(abandonedEvent(item)))
	}
}

func (d *sessionDriver) RefuseSeed(task string, sender handoffSender) {
	d.announceRefused(queued{ev: handoffEvent(task, sender)})
}

const (
	interruptSendTimeout = 2 * time.Second
	authorHandoff        = "handoff"
)

func isOrchestratedTurn(ev contracts.Event) bool {
	return ev.Who == authorSeed || ev.Who == authorHandoff
}

func (d *sessionDriver) Interrupt() {
	if d.compaction.Running() {
		d.interrupts.Add(1)
	}
	d.parked.Interrupt()
	d.signIns.Interrupt()
	d.discardParkedForInterrupt()
	d.discardQueuedKept()
	go d.link.Offer(contracts.Event{T: eventwire.EventInterrupt}, interruptSendTimeout)
}

func (d *sessionDriver) emitPaused(ctx context.Context, reason pause.Reason) {
	d.voice.Say(ctx, contracts.Event{T: eventwire.EventPaused, Text: reason.String()})
}

type handoffSender struct {
	delegated bool
	exchange  exchange
}

type exchange struct {
	from  string
	genre state.ExchangeGenre
}

func (e exchange) sentBySession() bool {
	return e.from != ""
}

func (d *sessionDriver) Seed(task string) bool {
	return d.SeedFrom(task, handoffSender{})
}

func (d *sessionDriver) SeedFrom(task string, sender handoffSender) bool {
	return d.enqueue(queued{ev: handoffEvent(task, sender), exchange: sender.exchange, guaranteed: true}) == nil
}

func (d *sessionDriver) SeedAttempt(task string, sender handoffSender) bool {
	return d.enqueueAttempt(queued{ev: handoffEvent(task, sender), exchange: sender.exchange, guaranteed: true}) == nil
}

func handoffEvent(task string, sender handoffSender) contracts.Event {
	return contracts.Event{T: eventwire.EventInput, Who: authorHandoff, Text: task, TurnID: newTurnID(), Delegated: sender.delegated, From: sender.exchange.from}
}

func (d *sessionDriver) SeedAndWait(ctx context.Context, task string) (string, error) {
	return d.SeedAndWaitWithTurnID(ctx, task, newTurnID(), exchange{})
}

func seedExchange(ctx context.Context) exchange {
	session := authz.PrincipalFrom(ctx).Session
	if session == "" {
		return exchange{}
	}
	return exchange{from: session, genre: state.GenreMessage}
}

func seedEvent(task, turnID string, sent exchange) contracts.Event {
	return contracts.Event{T: eventwire.EventInput, Who: authorSeed, Text: task, TurnID: turnID, From: sent.from}
}

type awaitedReply struct {
	turnID  string
	reply   chan string
	failure chan error
}

func (d *sessionDriver) SeedAndWaitWithTurnID(ctx context.Context, task, turnID string, sent exchange) (string, error) {
	awaited := &awaitedReply{turnID: turnID, reply: make(chan string, 1), failure: make(chan error, 1)}
	d.seenMu.Lock()
	d.pendingReply = awaited
	d.seenMu.Unlock()
	item := queued{ev: seedEvent(task, turnID, sent), interrupts: d.interrupts.Load(), guaranteed: true}
	if err := d.queue.Push(ctx.Done(), item, nil); err != nil {
		d.abandonItem(ctx, item)
		d.clearAwaitedReply(awaited)
		return "", err
	}
	select {
	case r := <-awaited.reply:
		return r, nil
	case err := <-awaited.failure:
		return "", err
	case <-ctx.Done():
		d.clearAwaitedReply(awaited)
		select {
		case r := <-awaited.reply:
			return r, nil
		case err := <-awaited.failure:
			return "", err
		default:
			return "", errSeedTimeout
		}
	}
}

func (d *sessionDriver) failAwaitedReply(turnID string, err error) {
	d.seenMu.Lock()
	defer d.seenMu.Unlock()
	if d.pendingReply != nil && d.pendingReply.turnID == turnID {
		d.pendingReply.failure <- err
		d.pendingReply = nil
	}
}

func (d *sessionDriver) clearAwaitedReply(awaited *awaitedReply) {
	d.seenMu.Lock()
	defer d.seenMu.Unlock()
	if d.pendingReply == awaited {
		d.pendingReply = nil
	}
}

func (d *sessionDriver) run(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	defer d.delivery.Stop(ctx)
	defer cancel()
	d.salons.Start(ctx)
	d.delivery.Start(ctx)
	d.pump(ctx)
}

func (d *sessionDriver) submit(ctx context.Context, inbound contracts.Inbound, sent exchange) error {
	return d.submitRead(ctx, inbound, sent, nil)
}

func (d *sessionDriver) submitRead(ctx context.Context, inbound contracts.Inbound, sent exchange, read *readledger.Entry) error {
	d.journal(inbound.AuthorID)
	atts := d.resolveAttachments(ctx, contracts.Message{
		ID:          string(inbound.MessageID),
		Content:     inbound.Text,
		AuthorID:    inbound.AuthorID,
		AuthorName:  inbound.Author,
		Attachments: inbound.Attachments,
	})
	item := queued{
		ev:         contracts.Event{T: eventwire.EventInput, Who: inbound.Author, Origin: inbound.Conversation.Gateway, Text: inbound.Text, Attachments: atts, Turn: inbound.Context, AuthorID: eventAuthorID(inbound, sent), From: sent.from},
		origin:     inbound.Conversation,
		exchange:   sent,
		interrupts: d.interrupts.Load(),
		read:       read,
	}
	err := d.queue.Push(ctx.Done(), item, nil)
	if err != nil {
		d.retireItem(ctx, item)
	}
	return err
}

func eventAuthorID(inbound contracts.Inbound, sent exchange) string {
	if sent.sentBySession() || inbound.AuthorID == authz.LocalPersonID {
		return ""
	}
	return inbound.AuthorID
}

func humanFrame(event contracts.Event) contracts.Event {
	return contracts.Event{T: eventwire.EventHuman, Who: event.Who, Origin: event.Origin, Text: event.Text, Delegated: event.Delegated, AuthorID: event.AuthorID, From: event.From}
}
