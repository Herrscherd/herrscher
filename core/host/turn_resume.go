package host

import (
	"context"
	"log/slog"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	maxParkedTurns     = 8
	parkedDropCapacity = maxParkedTurns * 2
	parkedExcerptRunes = 60
)

const (
	discardSuperseded  = "superseded"
	discardInterrupted = "interrupted"
	discardLost        = "lost"
	discardOverflow    = "overflow"
)

type parkedTurnStore interface {
	ParkedTurns(name string) []state.ParkedTurn
	AddParkedTurn(name string, turn state.ParkedTurn, limit int) (bool, error)
	DropParkedTurn(name, id string) (bool, error)
}

type parkedDrop struct {
	item queued
	key  messageKey
}

func parkedRefusalKey(reason state.PauseReason) messageKey {
	if reason == state.PausedDayCost {
		return msgTurnBudgetRefusedParkedDay
	}
	return msgTurnBudgetRefusedParked
}

func (d *sessionDriver) parkRefused(item queued, reason state.PauseReason) bool {
	if isOrchestratedTurn(item.ev) || d.parkStore == nil {
		return false
	}
	return d.park(item, reason)
}

func (d *sessionDriver) park(item queued, reason state.PauseReason) bool {
	id := item.parkID
	if id == "" {
		id = newRecordToken()
	}
	kept, err := d.parkStore.AddParkedTurn(d.name, state.ParkedTurn{ID: id, Event: item.ev, Origin: item.origin, Refusal: reason}, maxParkedTurns)
	d.unclaimParked(id)
	if err != nil {
		slog.Error("a refused turn cannot be kept", "session", d.name, "err", err)
		return false
	}
	if !kept {
		logDiscard(d.name, item, discardOverflow)
		return false
	}
	if reason == state.PausedDayCost {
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

func (d *sessionDriver) durableParked() []state.ParkedTurn {
	if d.parkStore == nil {
		return nil
	}
	return d.parkStore.ParkedTurns(d.name)
}

func parkedItem(turn state.ParkedTurn) queued {
	return queued{ev: turn.Event, origin: turn.Origin, parkID: turn.ID}
}

func (d *sessionDriver) hasUnclaimedParked() bool {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	for _, turn := range d.durableParked() {
		if !d.parkedClaims[turn.ID] {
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
	for _, turn := range d.durableParked() {
		if d.parkedClaims[turn.ID] {
			continue
		}
		d.parkedClaims[turn.ID] = true
		item := parkedItem(turn)
		item.resumed = true
		item.resumeSeq = d.inputs.Load()
		item.interrupts = d.interrupts.Load()
		items = append(items, item)
	}
	return items
}

func (d *sessionDriver) unclaimedParked() []queued {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	var items []queued
	for _, turn := range d.durableParked() {
		if !d.parkedClaims[turn.ID] {
			items = append(items, parkedItem(turn))
		}
	}
	return items
}

func (d *sessionDriver) unclaimParked(id string) {
	if id == "" {
		return
	}
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	delete(d.parkedClaims, id)
}

func (d *sessionDriver) keptItems() []queued {
	var items []queued
	for _, turn := range d.durableParked() {
		items = append(items, parkedItem(turn))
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
		for _, item := range kept {
			driver.abandonItem(ctx, item)
		}
	}
}

func (d *sessionDriver) resumeParked() {
	if !d.hasUnclaimedParked() {
		return
	}
	if verdict := d.gate.Check(d.name); verdict.Reason != 0 {
		if verdict.Reason == state.PausedDayCost {
			d.wakeDayCapRelief()
		}
		return
	}
	for _, item := range d.claimParked() {
		if err := d.queue.push(nil, item, expiredWait()); err != nil {
			d.discard(item, msgTurnParkLost, discardLost)
		}
	}
}

func (d *sessionDriver) discardParked(key messageKey, reason string) {
	for _, item := range d.unclaimedParked() {
		d.discard(item, key, reason)
	}
}

func expiredWait() <-chan time.Time {
	expired := make(chan time.Time, 1)
	expired <- time.Now()
	return expired
}

func (d *sessionDriver) supersedeParkedFor(item queued) {
	if item.ev.T != eventwire.EventInput || item.resumed {
		return
	}
	d.discardParked(msgTurnParkSuperseded, discardSuperseded)
}

func (d *sessionDriver) discardParkedForInterrupt() {
	d.discardParked(msgTurnParkInterrupted, discardInterrupted)
}

func (d *sessionDriver) discardSupersededResume(item queued) {
	if item.interrupts != d.interrupts.Load() {
		d.discard(item, msgTurnParkInterrupted, discardInterrupted)
		return
	}
	d.discard(item, msgTurnParkSuperseded, discardSuperseded)
}

func (d *sessionDriver) settleParked(item queued) {
	if item.parkID == "" {
		return
	}
	if _, err := d.parkStore.DropParkedTurn(d.name, item.parkID); err != nil {
		slog.Error("an accepted turn cannot be removed from the kept turns", "session", d.name, "err", err)
	}
	d.unclaimParked(item.parkID)
}

func (d *sessionDriver) abandonUnstarted(ctx context.Context, item queued) {
	if item.parkID != "" && ctx.Err() != nil {
		d.unclaimParked(item.parkID)
		return
	}
	d.settleParked(item)
	d.abandonItem(ctx, item)
}

func (d *sessionDriver) discard(item queued, key messageKey, reason string) {
	logDiscard(d.name, item, reason)
	d.settleParked(item)
	select {
	case d.drops <- parkedDrop{item: item, key: key}:
	default:
		slog.Warn("the notice of a discarded turn cannot be queued", "session", d.name, "reason", reason)
	}
}

func (d *sessionDriver) discardNotice(drop parkedDrop) contracts.Event {
	text := d.hostText(drop.key, map[string]any{
		authorParam:  drop.item.ev.Who,
		excerptParam: excerpt(drop.item.ev.Text),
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
	return item.resumed && (item.resumeSeq != d.inputs.Load() || item.interrupts != d.interrupts.Load())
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
		driver.resumeParked()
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
