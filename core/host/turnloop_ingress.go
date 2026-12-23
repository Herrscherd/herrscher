package host

import (
	"context"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func (d *sessionDriver) Pick(value string) bool {
	return d.enqueue(queued{ev: contracts.Event{T: eventwire.EventPick, Value: value}}) == nil
}

func (d *sessionDriver) enqueueAttempt(item queued) error {
	item.interrupts = d.interrupts.Load()
	return d.queue.push(nil, item, time.After(d.enqueueTimeout))
}

func (d *sessionDriver) enqueue(item queued) error {
	err := d.enqueueAttempt(item)
	if err != nil {
		d.announceRefused(item)
	}
	return err
}

func (d *sessionDriver) announceRefused(item queued) {
	if item.ev.T != eventwire.EventInput || d.emitTap == nil {
		return
	}
	event := abandonedEvent(item)
	event.SessionIncarnation = d.incarnation
	d.emitTap(event)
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
	if d.compacting.Load() {
		d.interrupts.Add(1)
	}
	d.parkEpoch.Add(1)
	d.cancelSuspension()
	d.discardParkedForInterrupt()
	d.discardQueuedKept()
	go func() {
		select {
		case d.toBridge <- contracts.Event{T: eventwire.EventInterrupt}:
		case <-time.After(interruptSendTimeout):
		}
	}()
}

func (d *sessionDriver) emitPaused(ctx context.Context, reason state.PauseReason) {
	d.fanOutHost(ctx, contracts.Event{T: eventwire.EventPaused, Text: reason.String()})
}

type handoffSender struct {
	delegated bool
}

func (d *sessionDriver) Seed(task string) bool {
	return d.SeedFrom(task, handoffSender{})
}

func (d *sessionDriver) SeedFrom(task string, sender handoffSender) bool {
	return d.enqueue(queued{ev: handoffEvent(task, sender), guaranteed: true}) == nil
}

func (d *sessionDriver) SeedAttempt(task string, sender handoffSender) bool {
	return d.enqueueAttempt(queued{ev: handoffEvent(task, sender), guaranteed: true}) == nil
}

func handoffEvent(task string, sender handoffSender) contracts.Event {
	return contracts.Event{T: eventwire.EventInput, Who: authorHandoff, Text: task, TurnID: newTurnID(), Delegated: sender.delegated}
}

func (d *sessionDriver) SeedAndWait(ctx context.Context, task string) (string, error) {
	return d.SeedAndWaitWithTurnID(ctx, task, newTurnID())
}

type awaitedReply struct {
	turnID  string
	reply   chan string
	failure chan error
}

func (d *sessionDriver) SeedAndWaitWithTurnID(ctx context.Context, task, turnID string) (string, error) {
	awaited := &awaitedReply{turnID: turnID, reply: make(chan string, 1), failure: make(chan error, 1)}
	d.seenMu.Lock()
	d.pendingReply = awaited
	d.seenMu.Unlock()
	item := queued{ev: contracts.Event{T: eventwire.EventInput, Who: authorSeed, Text: task, TurnID: turnID}, interrupts: d.interrupts.Load(), guaranteed: true}
	if err := d.queue.push(ctx.Done(), item, nil); err != nil {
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
	defer d.stopHeld(ctx)
	defer cancel()
	d.setHeldLifetime(ctx)
	d.bindMu.Lock()
	d.startPoll = func(reader contracts.ChannelReader, kind string) context.CancelFunc {
		pollCtx, cancel := context.WithCancel(ctx)
		go d.poll(pollCtx, reader, kind)
		return cancel
	}
	d.reconcilePollersLocked(d.gateways)
	d.bindMu.Unlock()
	d.goRelease(func() { d.deliverNotices(ctx) })
	d.goRelease(func() { d.reportUndelivered(ctx) })
	d.pump(ctx)
}

func (d *sessionDriver) reconcilePollersLocked(gateways []contracts.GatewaySet) {
	if d.startPoll == nil {
		return
	}
	if d.pollers == nil {
		d.pollers = make(map[contracts.ChannelReader]context.CancelFunc)
	}
	wanted := make(map[contracts.ChannelReader]string)
	for _, gateway := range gateways {
		if gateway.Reader != nil {
			wanted[gateway.Reader] = gatewayKind(gateway)
		}
	}
	for reader, cancel := range d.pollers {
		if _, keep := wanted[reader]; !keep {
			cancel()
			delete(d.pollers, reader)
		}
	}
	for reader, kind := range wanted {
		if _, running := d.pollers[reader]; running {
			continue
		}
		d.pollers[reader] = d.startPoll(reader, kind)
	}
}

func gatewayKind(set contracts.GatewaySet) string {
	if set.Gateway == nil {
		return ""
	}
	return set.Gateway.Manifest().Kind
}

func (d *sessionDriver) poll(ctx context.Context, reader contracts.ChannelReader, kind string) {
	channel := d.channel
	if channel == "" {
		channel = reader.DefaultChannel()
	}
	log := obs.Stderr(false).With("component", "poll", keySession, d.name, "channel", channel)
	var last string
	if d.channel != "" {
		cursor, ok := initPollCursor(ctx, reader, channel, log)
		if !ok {
			return
		}
		last = cursor
	}
	d.pollLoop(ctx, reader, channel, last, kind, log)
}

func initPollCursor(ctx context.Context, reader contracts.ChannelReader, channel string, log *slog.Logger) (string, bool) {
	for delay := time.Second; ; delay = min(backoffFactor*delay, maxPollBackoff) {
		msgs, err := reader.Read(ctx, channel, 1, "")
		if err == nil {
			return lastMessageID(msgs), true
		}
		log.Warn("cursor init failed; retrying rather than replaying history", "err", err, "retry_in", delay)
		if !sleepOrDone(ctx, delay) {
			return "", false
		}
	}
}

func lastMessageID(msgs []contracts.Message) string {
	if len(msgs) == 0 {
		return ""
	}
	return msgs[len(msgs)-1].ID
}

func sleepOrDone(ctx context.Context, delay time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(delay):
		return true
	}
}

func (d *sessionDriver) pollLoop(ctx context.Context, reader contracts.ChannelReader, channel, last, kind string, log *slog.Logger) {
	delay := pollInterval
	for ctx.Err() == nil {
		msgs, err := reader.Read(ctx, channel, pollBatchSize, last)
		if err != nil {
			delay = min(backoffFactor*delay, maxPollBackoff)
			log.Warn("poll read failed", "err", err, "retry_in", delay)
		} else {
			delay = pollInterval
			var ok bool
			if last, ok = d.forwardPolled(ctx, kind, msgs, last); !ok {
				return
			}
		}
		if !sleepOrDone(ctx, delay) {
			return
		}
	}
}

func (d *sessionDriver) forwardPolled(ctx context.Context, kind string, msgs []contracts.Message, last string) (string, bool) {
	for _, msg := range msgs {
		if msg.AuthorBot {
			continue
		}
		last = msg.ID
		inbound := contracts.Inbound{
			Author:      msg.AuthorName,
			AuthorID:    msg.AuthorID,
			Text:        msg.Content,
			Attachments: msg.Attachments,
			MessageID:   contracts.MessageID(msg.ID),
		}
		if d.relayMention(ctx, kind, inbound) {
			continue
		}
		if err := d.submit(ctx, inbound); err != nil {
			return last, false
		}
	}
	return last, true
}

func (d *sessionDriver) submit(ctx context.Context, inbound contracts.Inbound) error {
	d.journal(inbound.AuthorID)
	atts := d.resolveAttachments(ctx, contracts.Message{
		ID:          string(inbound.MessageID),
		Content:     inbound.Text,
		AuthorID:    inbound.AuthorID,
		AuthorName:  inbound.Author,
		Attachments: inbound.Attachments,
	})
	item := queued{
		ev:         contracts.Event{T: eventwire.EventInput, Who: inbound.Author, Origin: inbound.Conversation.Gateway, Text: inbound.Text, Attachments: atts, Turn: inbound.Context},
		origin:     inbound.Conversation,
		interrupts: d.interrupts.Load(),
	}
	err := d.queue.push(ctx.Done(), item, nil)
	if err != nil {
		d.abandonItem(ctx, item)
	}
	return err
}
