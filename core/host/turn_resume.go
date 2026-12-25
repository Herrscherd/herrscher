package host

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errQueueKeptNotSaved = localized.NewSentinel(clitext.HostFaultQueueKeptNotSaved, "the kept turn could not be written to the store, nothing was changed")

const (
	maxParkedTurns     = 8
	parkedExcerptRunes = 60
)

const (
	discardInterrupted = "interrupted"
	discardOverflow    = "overflow"
)

type parkedTurnStore interface {
	ParkedTurns(name string) []state.ParkedTurn
	AddParkedTurn(name string, turn state.ParkedTurn, limit int) (bool, error)
	DropParkedTurn(name, id string) (bool, error)
	EditParkedTurn(name, id string, event contracts.Event) (bool, error)
}

type parkedDrop struct {
	item queued
	key  clitext.Key
}

func (d *sessionDriver) parkedRefusalText(reason state.PauseReason) string {
	if reason == state.PausedDayCost {
		return d.hostText(clitext.TurnBudgetRefusedParkedDay, nil)
	}
	return d.hostText(clitext.TurnBudgetRefusedParked, d.pauseParams(reason))
}

func (d *sessionDriver) pauseParams(reason state.PauseReason) clitext.Params {
	return clitext.Params{clitext.ParamReason: d.hostText(pauseReasonLabel(reason), nil)}
}

func (d *sessionDriver) parkRefused(item queued, reason state.PauseReason) bool {
	if isOrchestratedTurn(item.ev) || d.parkStore == nil {
		return false
	}
	return d.park(item, reason)
}

func (d *sessionDriver) park(item queued, reason state.PauseReason) bool {
	parkID := item.parkID
	if parkID == "" {
		parkID = rand.Text()
	}
	turn := state.ParkedTurn{ID: parkID, Event: item.ev, OriginGateway: item.origin.Gateway, OriginID: item.origin.ID, MessageID: item.read.MessageID(), Refusal: reason}
	kept, err := d.recordParked(&turn)
	if err != nil {
		slog.Error("a refused turn cannot be kept", "session", d.name, "err", err)
		return false
	}
	if !kept {
		logDiscard(d.name, item, discardOverflow)
		return false
	}
	item.read.Settle()
	if reason == state.PausedDayCost {
		d.wakeDayCapRelief()
	}
	return true
}

func (d *sessionDriver) recordParked(turn *state.ParkedTurn) (bool, error) {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	kept, err := d.parkStore.AddParkedTurn(d.name, *turn, maxParkedTurns)
	delete(d.parkedClaims, turn.ID)
	return kept, err
}

func (d *sessionDriver) wakeDayCapRelief() {
	if d.onDayCapParked != nil {
		d.onDayCapParked()
	}
}

func (d *sessionDriver) openTurn(started time.Time) {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	d.turnStart = started
}

func (d *sessionDriver) closeTurn() {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	d.turnStart = time.Time{}
}

func (d *sessionDriver) TurnStartedAt() (time.Time, bool) {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	if d.turnStart.IsZero() {
		return time.Time{}, false
	}
	return d.turnStart, true
}

func (d *sessionDriver) durableParked() []*state.ParkedTurn {
	if d.parkStore == nil {
		return nil
	}
	turns := d.parkStore.ParkedTurns(d.name)
	parked := make([]*state.ParkedTurn, 0, len(turns))
	for index := range turns {
		parked = append(parked, &turns[index])
	}
	return parked
}

func parkedItem(turn *state.ParkedTurn) queued {
	origin := contracts.Conversation{Gateway: turn.OriginGateway, ID: turn.OriginID}
	return queued{ev: turn.Event, origin: origin, parkID: turn.ID}
}

func (d *sessionDriver) claimable(turn *state.ParkedTurn) bool {
	return !d.parkedClaims[turn.ID] && !d.heldParked[turn.ID] && !d.removedParked[turn.ID]
}

func (d *sessionDriver) hasUnclaimedParked() bool {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	for _, turn := range d.durableParked() {
		if d.claimable(turn) {
			return true
		}
	}
	return false
}

func (d *sessionDriver) hasRelaunchableDayParked() bool {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	for _, turn := range d.durableParked() {
		if turn.Refusal == state.PausedDayCost && d.claimable(turn) {
			return true
		}
	}
	return false
}

func (d *sessionDriver) claimParked() []queued {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	if d.parkedClaims == nil {
		d.parkedClaims = make(map[string]bool)
	}
	var items []queued
	epoch := d.parkEpoch.Load()
	for _, turn := range d.durableParked() {
		if !d.claimable(turn) {
			continue
		}
		d.parkedClaims[turn.ID] = true
		item := parkedItem(turn)
		item.resumed = true
		item.interrupts = d.interrupts.Load()
		item.parkEpoch = epoch
		items = append(items, item)
	}
	return items
}

func (d *sessionDriver) unclaimedParked() []queued {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	var items []queued
	for _, turn := range d.durableParked() {
		if !d.parkedClaims[turn.ID] && !d.removedParked[turn.ID] {
			items = append(items, parkedItem(turn))
		}
	}
	return items
}

func (d *sessionDriver) unclaimParked(parkID string) {
	if parkID == "" {
		return
	}
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	delete(d.parkedClaims, parkID)
}

func (d *sessionDriver) holdParked(parkID string) {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	delete(d.parkedClaims, parkID)
	if d.heldParked == nil {
		d.heldParked = make(map[string]bool)
	}
	d.heldParked[parkID] = true
}

func (d *sessionDriver) releaseHeldParked() {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	clear(d.heldParked)
}

func (d *sessionDriver) removeParkedInMemory(parkID string) {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	delete(d.parkedClaims, parkID)
	delete(d.heldParked, parkID)
	if d.removedParked == nil {
		d.removedParked = make(map[string]bool)
	}
	d.removedParked[parkID] = true
}

func (d *sessionDriver) retryRemovals() {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	for parkID := range d.removedParked {
		if _, err := d.parkStore.DropParkedTurn(d.name, parkID); err != nil {
			slog.Error("a removed turn is still in the store", "session", d.name, "err", err)
			continue
		}
		delete(d.removedParked, parkID)
	}
}

func (d *sessionDriver) keptItems() []queued {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	var items []queued
	for _, turn := range d.durableParked() {
		if !d.removedParked[turn.ID] {
			items = append(items, parkedItem(turn))
		}
	}
	return items
}

func (t *sessionTable) keptTurnsAbandonment(name string) func(context.Context) {
	driver := t.lookup(name)
	if driver == nil {
		return func(context.Context) {}
	}
	kept := driver.keptItems()
	return func(ctx context.Context) {
		for index := range kept {
			driver.abandonItem(ctx, kept[index])
		}
	}
}

func (d *sessionDriver) resumeParked() {
	d.retryRemovals()
	if !d.hasUnclaimedParked() {
		return
	}
	if verdict := d.gate.Check(d.name); verdict.Reason != 0 {
		if verdict.Reason == state.PausedDayCost {
			d.wakeDayCapRelief()
		}
		return
	}
	items := d.claimParked()
	if err := d.queue.PushFront(items); err != nil {
		for index := range items {
			d.unclaimParked(items[index].parkID)
		}
	}
}

func (d *sessionDriver) resumeParkedOnTrigger() {
	d.releaseHeldParked()
	d.resumeParked()
}

func (d *sessionDriver) nextQueued() (queued, bool) {
	d.resumeParked()
	return d.queue.Take()
}

func (d *sessionDriver) discardParked(key clitext.Key, reason string) {
	items := d.unclaimedParked()
	for index := range items {
		d.discard(items[index], key, reason)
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
	if err := d.forgetParked(item.parkID); err != nil {
		slog.Error("a kept turn cannot be removed from the store", "session", d.name, "err", err)
		d.holdParked(item.parkID)
		return false
	}
	return true
}

func (d *sessionDriver) forgetParked(parkID string) error {
	if parkID == "" {
		return nil
	}
	if _, err := d.parkStore.DropParkedTurn(d.name, parkID); err != nil {
		return err
	}
	d.unclaimParked(parkID)
	return nil
}

func (item queued) unparked() queued {
	item.resumed = false
	item.parkID = ""
	item.parkEpoch = 0
	return item
}

func (d *sessionDriver) keepRefused(item queued, reason state.PauseReason) (string, bool) {
	if d.parkRefused(item, reason) {
		return d.parkedRefusalText(reason), true
	}
	if d.settleParked(item) {
		return d.hostText(clitext.TurnBudgetRefused, d.pauseParams(reason)), false
	}
	return d.hostText(clitext.TurnParkStoreFailed, nil), true
}

func (d *sessionDriver) refuseTurn(ctx context.Context, item queued, reason state.PauseReason) {
	d.emitPaused(ctx, reason)
	text, kept := d.keepRefused(item, reason)
	if isOrchestratedTurn(item.ev) {
		d.failAwaitedReply(item.ev.TurnID, errSeedRefusedBudget)
	}
	d.fanOut(ctx, contracts.Event{T: eventwire.EventStatus, Text: text})
	if !kept {
		d.abandonItem(ctx, item)
	}
}

func (d *sessionDriver) abandonUnstarted(ctx context.Context, item queued) {
	if item.parkID != "" && ctx.Err() != nil {
		d.unclaimParked(item.parkID)
		return
	}
	if d.settleParked(item) {
		d.abandonItem(ctx, item)
	}
}

func (d *sessionDriver) retire(item queued) {
	if !d.settleParked(item) {
		d.removeParkedInMemory(item.parkID)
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
	return d.dropUnclaimedKept(ctx, messageID)
}

func (d *sessionDriver) dropWithdrawn(ctx context.Context, withdrawn *turnqueue.Withdrawn[queued]) error {
	item := withdrawn.Item()
	if err := d.forgetParked(item.parkID); err != nil {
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

func (d *sessionDriver) dropUnclaimedKept(ctx context.Context, messageID string) error {
	unclaimed := d.unclaimedParked()
	for index := range unclaimed {
		if unclaimed[index].parkID == messageID {
			return d.dropStoredUnclaimed(ctx, unclaimed[index])
		}
	}
	return turnqueue.ErrNotWaiting
}

func (d *sessionDriver) dropStoredUnclaimed(ctx context.Context, item queued) error {
	if !d.claimUnclaimed(item.parkID) {
		return turnqueue.ErrNotWaiting
	}
	if err := d.forgetParked(item.parkID); err != nil {
		slog.Error("a kept turn cannot be removed from the store", "session", d.name, "err", err)
		d.unclaimParked(item.parkID)
		return errQueueKeptNotSaved
	}
	d.abandonItem(ctx, item)
	return nil
}

func (d *sessionDriver) claimUnclaimed(parkID string) bool {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	if d.parkedClaims[parkID] || d.removedParked[parkID] {
		return false
	}
	if d.parkedClaims == nil {
		d.parkedClaims = make(map[string]bool)
	}
	d.parkedClaims[parkID] = true
	return true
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
	d.stateMu.Lock()
	edited, err := d.parkStore.EditParkedTurn(d.name, parkID, event)
	d.stateMu.Unlock()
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
	text := d.hostText(drop.key, map[string]any{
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
	return item.resumed && item.parkEpoch != d.parkEpoch.Load()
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
