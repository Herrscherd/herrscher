package host

import (
	"context"
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/obs"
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
	go d.link.Offer(contracts.Event{T: eventwire.EventInterrupt}, interruptSendTimeout)
}

func (d *sessionDriver) emitPaused(ctx context.Context, reason state.PauseReason) {
	d.fanOutHost(ctx, contracts.Event{T: eventwire.EventPaused, Text: reason.String()})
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
	defer d.stopHeld(ctx)
	defer cancel()
	d.setHeldLifetime(ctx)
	d.bindMu.Lock()
	d.startPoll = func(key pollKey, kind string) context.CancelFunc {
		pollCtx, cancel := context.WithCancel(ctx)
		ledger := d.newReadLedger(kind, key)
		go d.poll(pollCtx, key, kind, ledger)
		return stopPolling(ledger, cancel)
	}
	d.reconcilePollersLocked(d.gateways)
	d.bindMu.Unlock()
	d.goRelease(func() { d.deliverNotices(ctx) })
	d.goRelease(func() { d.reportUndelivered(ctx) })
	d.pump(ctx)
}

func stopPolling(ledger *readledger.Ledger, cancel context.CancelFunc) context.CancelFunc {
	return func() {
		ledger.Retire()
		cancel()
	}
}

func (d *sessionDriver) newReadLedger(kind string, key pollKey) *readledger.Ledger {
	if !key.pinned {
		return &readledger.Ledger{}
	}
	return readledger.New(d.savedSettledReads(kind, key.channel), d.parkedMessages(kind, key.channel), func(cursor string, settled []string) {
		d.keepReadCursor(kind, key.channel, cursor, settled)
	})
}

type pollKey struct {
	reader  contracts.ChannelReader
	channel string
	pinned  bool
}

func (d *sessionDriver) reconcilePollersLocked(gateways []contracts.GatewaySet) {
	if d.startPoll == nil {
		return
	}
	if d.pollers == nil {
		d.pollers = make(map[pollKey]context.CancelFunc)
	}
	wanted := make(map[pollKey]string)
	for _, gateway := range gateways {
		if gateway.Reader == nil {
			continue
		}
		kind := gatewayKind(gateway)
		key := d.pollTargetLocked(kind, gateway.Reader)
		if _, seen := wanted[key]; !seen {
			wanted[key] = kind
		}
	}
	for key, cancel := range d.pollers {
		if _, keep := wanted[key]; !keep {
			cancel()
			delete(d.pollers, key)
		}
	}
	for key, kind := range wanted {
		if _, running := d.pollers[key]; running {
			continue
		}
		d.pollers[key] = d.startPoll(key, kind)
	}
}

func (d *sessionDriver) pollTargetLocked(kind string, reader contracts.ChannelReader) pollKey {
	if salon := d.salons[kind]; salon != "" {
		return pollKey{reader: reader, channel: salon, pinned: true}
	}
	if d.channel != "" {
		return pollKey{reader: reader, channel: d.channel, pinned: true}
	}
	return pollKey{reader: reader, channel: reader.DefaultChannel()}
}

func (d *sessionDriver) poll(ctx context.Context, key pollKey, kind string, ledger *readledger.Ledger) {
	log := obs.Stderr(false).With("component", "poll", keySession, d.name, "channel", key.channel)
	var last string
	emptyRestore := false
	if key.pinned {
		cursor, restored, ok := d.resumePollCursor(ctx, key, kind, log)
		if !ok {
			return
		}
		last = cursor
		emptyRestore = restored && cursor == ""
	}
	ledger.Begin(last)
	d.pollLoop(ctx, key, kind, last, ledger, emptyRestore, log)
}

func (d *sessionDriver) resumePollCursor(ctx context.Context, key pollKey, kind string, log *slog.Logger) (string, bool, bool) {
	if saved, ok := d.savedReadCursor(kind, key.channel); ok {
		return saved, true, true
	}
	cursor, ok := initPollCursor(ctx, key.reader, key.channel, log)
	if !ok {
		return "", false, false
	}
	d.keepReadCursor(kind, key.channel, cursor, nil)
	return cursor, false, true
}

func (d *sessionDriver) savedReadCursor(kind, channel string) (string, bool) {
	if d.cursorStore == nil {
		return "", false
	}
	return d.cursorStore.ReadCursor(d.name, kind, channel)
}

func (d *sessionDriver) savedSettledReads(kind, channel string) []string {
	if d.cursorStore == nil {
		return nil
	}
	return d.cursorStore.SettledReads(d.name, kind, channel)
}

func (d *sessionDriver) parkedMessages(kind, channel string) []string {
	if d.parkStore == nil {
		return nil
	}
	var messages []string
	turns := d.parkStore.ParkedTurns(d.name)
	for index := range turns {
		if turns[index].MessageID != "" && turns[index].OriginGateway == kind && turns[index].OriginID == channel {
			messages = append(messages, turns[index].MessageID)
		}
	}
	return messages
}

func (d *sessionDriver) keepReadCursor(kind, channel, message string, settled []string) {
	if d.cursorStore == nil {
		return
	}
	end := d.persists.begin()
	defer end()
	if _, err := d.cursorStore.SetReadCursor(d.name, kind, channel, message, settled...); err != nil {
		warnToCaused(d.messages, d.warnings, d.textLanguage()(), err, clitext.WarnSessionReadCursor, map[string]any{clitext.ParamName: d.name})
	}
}

func (d *sessionDriver) warnEmptyReadCursor(channel string) {
	warnTo(d.messages, d.warnings, d.textLanguage()(), clitext.WarnSessionReadEmpty, map[string]any{clitext.ParamName: d.name, clitext.ParamChannel: channel})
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

func (d *sessionDriver) pollLoop(ctx context.Context, key pollKey, kind, last string, ledger *readledger.Ledger, emptyRestore bool, log *slog.Logger) {
	origin := contracts.Conversation{Gateway: kind, ID: key.channel}
	delay := pollInterval
	for ctx.Err() == nil {
		msgs, err := key.reader.Read(ctx, key.channel, pollBatchSize, last)
		if err != nil {
			delay = min(backoffFactor*delay, maxPollBackoff)
			log.Warn("poll read failed", "err", err, "retry_in", delay)
		} else {
			delay = pollInterval
			if emptyRestore {
				emptyRestore = false
				d.warnFullFirstBatch(key.channel, msgs)
			}
			var ok bool
			last, ok = d.forwardPolled(ctx, msgs, last, origin, ledger)
			if !ok {
				return
			}
		}
		if !sleepOrDone(ctx, delay) {
			return
		}
	}
}

func (d *sessionDriver) warnFullFirstBatch(channel string, msgs []contracts.Message) {
	if len(msgs) == pollBatchSize {
		d.warnEmptyReadCursor(channel)
	}
}

func (d *sessionDriver) forwardPolled(ctx context.Context, msgs []contracts.Message, last string, origin contracts.Conversation, ledger *readledger.Ledger) (string, bool) {
	for _, msg := range msgs {
		if ctx.Err() != nil {
			return last, false
		}
		last = msg.ID
		if msg.AuthorBot {
			ledger.SettleBot(msg.ID)
			continue
		}
		read := ledger.Read(msg.ID)
		if read.Settled() {
			continue
		}
		inbound := contracts.Inbound{
			Author:       msg.AuthorName,
			AuthorID:     msg.AuthorID,
			Text:         msg.Content,
			Attachments:  msg.Attachments,
			MessageID:    contracts.MessageID(msg.ID),
			Conversation: origin,
		}
		if d.relayMention(ctx, origin.Gateway, inbound) {
			read.Settle()
			continue
		}
		if err := d.submitRead(ctx, inbound, exchange{}, read); err != nil {
			return last, false
		}
	}
	if len(msgs) < pollBatchSize {
		ledger.CaughtUp()
	}
	return last, true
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
		ev:         contracts.Event{T: eventwire.EventInput, Who: inbound.Author, Origin: inbound.Conversation.Gateway, Text: inbound.Text, Attachments: atts, Turn: inbound.Context},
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
