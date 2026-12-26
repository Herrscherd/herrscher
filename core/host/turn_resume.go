package host

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
)

var errQueueKeptNotSaved = localized.NewSentinel(clitext.HostFaultQueueKeptNotSaved, "the kept turn could not be written to the store, nothing was changed")

const parkedExcerptRunes = 60

const (
	discardInterrupted = "interrupted"
	discardOverflow    = "overflow"
)

type parkedDrop struct {
	item queued
	key  clitext.Key
}

func (d *sessionDriver) parkedRefusalText(reason pause.Reason) string {
	if reason == pause.DayCost {
		return d.tongue.Text(clitext.TurnBudgetRefusedParkedDay, nil)
	}
	return d.tongue.Text(clitext.TurnBudgetRefusedParked, d.pauseParams(reason))
}

func (d *sessionDriver) pauseParams(reason pause.Reason) clitext.Params {
	return clitext.Params{clitext.ParamReason: d.tongue.Text(pauseReasonLabel(reason), nil)}
}

func (d *sessionDriver) parkRefused(item queued, reason pause.Reason) bool {
	if isOrchestratedTurn(item.ev) || !d.parked.Keeps() {
		return false
	}
	return d.park(item, reason)
}

func (d *sessionDriver) park(item queued, reason pause.Reason) bool {
	kept, err := d.parked.Keep(parkedturns.Turn{ID: item.parkID, Event: item.ev, OriginGateway: item.origin.Gateway, OriginID: item.origin.ID, MessageID: item.read.MessageID(), Refusal: reason})
	if err != nil {
		slog.Error("a refused turn cannot be kept", "session", d.name, "err", err)
		return false
	}
	if !kept {
		logDiscard(d.name, item, discardOverflow)
		return false
	}
	item.read.Settle()
	if reason == pause.DayCost {
		d.wakeDayCapRelief()
	}
	return true
}

func (d *sessionDriver) wakeDayCapRelief() {
	if d.onDayCapParked != nil {
		d.onDayCapParked()
	}
}

func (d *sessionDriver) openTurn(started time.Time) {
	d.activity.reset()
	d.turnStartMu.Lock()
	defer d.turnStartMu.Unlock()
	d.turnStart = started
}

func (d *sessionDriver) closeTurn() {
	d.turnStartMu.Lock()
	defer d.turnStartMu.Unlock()
	d.turnStart = time.Time{}
}

func (d *sessionDriver) TurnStartedAt() (time.Time, bool) {
	d.turnStartMu.Lock()
	defer d.turnStartMu.Unlock()
	if d.turnStart.IsZero() {
		return time.Time{}, false
	}
	return d.turnStart, true
}

func parkedItem(turn *parkedturns.Turn) queued {
	origin := contracts.Conversation{Gateway: turn.OriginGateway, ID: turn.OriginID}
	return queued{ev: turn.Event, origin: origin, parkID: turn.ID}
}

func (d *sessionDriver) claimParked() []queued {
	turns, round := d.parked.Claim()
	items := make([]queued, 0, len(turns))
	for index := range turns {
		item := parkedItem(&turns[index])
		item.resumed = true
		item.interrupts = d.interrupts.Load()
		item.parkRound = round
		items = append(items, item)
	}
	return items
}

func (d *sessionDriver) retryRemovals() {
	if err := d.parked.RetryHidden(); err != nil {
		slog.Error("a removed turn is still in the store", "session", d.name, "err", err)
	}
}

func (t *sessionTable) keptTurnsAbandonment(name string) func(context.Context) {
	driver := t.lookup(name)
	if driver == nil {
		return func(context.Context) {}
	}
	kept := driver.parked.All()
	return func(ctx context.Context) {
		for index := range kept {
			driver.abandonItem(ctx, parkedItem(&kept[index]))
		}
	}
}

func (d *sessionDriver) resumeParked() {
	d.retryRemovals()
	if !d.parked.Claimable() {
		return
	}
	if verdict := d.gate.Check(d.name); verdict.Reason != 0 {
		if verdict.Reason == pause.DayCost {
			d.wakeDayCapRelief()
		}
		return
	}
	items := d.claimParked()
	if err := d.queue.PushFront(items); err != nil {
		for index := range items {
			d.parked.Release(items[index].parkID)
		}
	}
}

func (d *sessionDriver) resumeParkedOnTrigger() {
	d.parked.Unhold()
	d.resumeParked()
}

func (d *sessionDriver) nextQueued() (queued, bool) {
	d.resumeParked()
	return d.queue.Take()
}

func (d *sessionDriver) discardParked(key clitext.Key, reason string) {
	turns := d.parked.Waiting()
	for index := range turns {
		d.discard(parkedItem(&turns[index]), key, reason)
	}
}

func (d *sessionDriver) discardParkedForInterrupt() {
	d.discardParked(clitext.TurnParkInterrupted, discardInterrupted)
}

func (d *sessionDriver) discardQueuedKept() {
	resumed := d.queue.TakeResumed()
	for index := range resumed {
		d.discard(resumed[index], clitext.TurnParkInterrupted, discardInterrupted)
	}
}

func (d *sessionDriver) settleParked(item queued) bool {
	if err := d.parked.Forget(item.parkID); err != nil {
		slog.Error("a kept turn cannot be removed from the store", "session", d.name, "err", err)
		d.parked.Hold(item.parkID)
		return false
	}
	return true
}

func (item queued) unparked() queued {
	item.resumed = false
	item.parkID = ""
	item.parkRound = 0
	return item
}

func (d *sessionDriver) keepRefused(item queued, reason pause.Reason) (string, bool) {
	if d.parkRefused(item, reason) {
		return d.parkedRefusalText(reason), true
	}
	if d.settleParked(item) {
		return d.tongue.Text(clitext.TurnBudgetRefused, d.pauseParams(reason)), false
	}
	return d.tongue.Text(clitext.TurnParkStoreFailed, nil), true
}

func (d *sessionDriver) refuseTurn(ctx context.Context, item queued, reason pause.Reason) {
	d.emitPaused(ctx, reason)
	text, kept := d.keepRefused(item, reason)
	if isOrchestratedTurn(item.ev) {
		d.failAwaitedReply(item.ev.TurnID, errSeedRefusedBudget)
	}
	d.voice.Show(ctx, contracts.Event{T: eventwire.EventStatus, Text: text})
	if !kept {
		d.abandonItem(ctx, item)
	}
}

func (d *sessionDriver) abandonUnstarted(ctx context.Context, item queued) {
	if item.parkID != "" && ctx.Err() != nil {
		d.parked.Release(item.parkID)
		return
	}
	if d.settleParked(item) {
		d.abandonItem(ctx, item)
	}
}

func (d *sessionDriver) retire(item queued) {
	if !d.settleParked(item) {
		d.parked.Hide(item.parkID)
	}
}

func (d *sessionDriver) dropMessage(ctx context.Context, messageID string) error {
	withdrawn, err := d.queue.Withdraw(messageID)
	if err == nil {
		return d.dropWithdrawn(ctx, withdrawn)
	}
	if !errors.Is(err, turnqueue.ErrNotWaiting) {
		return err
	}
	return d.dropWaitingKept(ctx, messageID)
}

func (d *sessionDriver) dropWithdrawn(ctx context.Context, withdrawn *turnqueue.Withdrawn[queued]) error {
	item := withdrawn.Item()
	if err := d.parked.Forget(item.parkID); err != nil {
		slog.Error("a kept turn cannot be removed from the store", "session", d.name, "err", err)
		withdrawn.Restore(item)
		return errQueueKeptNotSaved
	}
	item.read.Settle()
	withdrawn.Confirm()
	if item.parkID != "" {
		d.abandonItem(ctx, item)
	}
	return nil
}

func (d *sessionDriver) dropWaitingKept(ctx context.Context, messageID string) error {
	turn, found, err := d.parked.Drop(messageID)
	if err != nil {
		slog.Error("a kept turn cannot be removed from the store", "session", d.name, "err", err)
		return errQueueKeptNotSaved
	}
	if !found {
		return turnqueue.ErrNotWaiting
	}
	d.abandonItem(ctx, parkedItem(&turn))
	return nil
}

func (d *sessionDriver) editQueued(messageID, text string) error {
	item, err := d.queue.Message(messageID)
	if err != nil {
		return err
	}
	if item.parkID != "" {
		if err := d.editKept(item.parkID, item.ev, text); err != nil {
			return err
		}
	}
	return d.queue.Edit(messageID, func(item *queued) { item.ev.Text = text })
}

func (d *sessionDriver) editKept(parkID string, event contracts.Event, text string) error {
	event.Text = text
	edited, err := d.parked.Edit(parkID, event)
	if err != nil || !edited {
		slog.Error("a kept turn cannot be edited in the store", "session", d.name, "err", err)
		return errQueueKeptNotSaved
	}
	return nil
}

func (d *sessionDriver) discard(item queued, key clitext.Key, reason string) {
	logDiscard(d.name, item, reason)
	d.retire(item)
	d.drops.push(parkedDrop{item: item, key: key})
}

func (d *sessionDriver) discardNotice(drop parkedDrop) contracts.Event {
	text := d.tongue.Text(drop.key, map[string]any{
		clitext.ParamAuthor:  drop.item.ev.Who,
		clitext.ParamExcerpt: excerpt(drop.item.ev.Text),
	})
	return contracts.Event{T: eventwire.EventStatus, Text: text}
}

func logDiscard(session string, item queued, reason string) {
	slog.Warn("a parked turn will not be relaunched", "session", session, "reason", reason, "author", item.ev.Who)
}

func excerpt(text string) string {
	runes := []rune(strings.Join(strings.Fields(text), " "))
	if len(runes) <= parkedExcerptRunes {
		return string(runes)
	}
	return string(runes[:parkedExcerptRunes]) + "..."
}

func (d *sessionDriver) supersededResume(item queued) bool {
	return item.resumed && d.parked.Interrupted(item.parkRound)
}

func (t *sessionTable) TurnStartedAt(name string) (time.Time, bool) {
	driver := t.lookup(name)
	if driver == nil {
		return time.Time{}, false
	}
	return driver.TurnStartedAt()
}

func (t *sessionTable) ResumeParkedTurn(name string) {
	if t.store != nil {
		if sess, ok := t.store.FindSession(name); !ok || sess.Archived {
			return
		}
	}
	if driver := t.lookup(name); driver != nil {
		driver.resumeParkedOnTrigger()
	}
}

func (t *sessionTable) resumeParkedTurns() {
	t.mu.Lock()
	names := make([]string, 0, len(t.m))
	for name := range t.m {
		names = append(names, name)
	}
	t.mu.Unlock()
	for _, name := range names {
		t.ResumeParkedTurn(name)
	}
}
