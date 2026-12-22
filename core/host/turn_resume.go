package host

import (
	"log/slog"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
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
	discardStopped     = "stopped"
	discardOverflow    = "overflow"
)

type parkedDrop struct {
	item queued
	key  messageKey
}

func (d *sessionDriver) park(item queued) bool {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	if len(d.parked) >= maxParkedTurns {
		logDiscard(d.name, item, discardOverflow)
		return false
	}
	d.parked = append(d.parked, item)
	return true
}

func (d *sessionDriver) parkRefused(item queued) bool {
	return !isOrchestratedTurn(item.ev) && d.park(item)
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

func (d *sessionDriver) hasParkedTurns() bool {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	return len(d.parked) > 0
}

func (d *sessionDriver) clearParked() []queued {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	items := d.parked
	d.parked = nil
	return items
}

func (d *sessionDriver) takeParked() []queued {
	items := d.clearParked()
	for idx := range items {
		items[idx].resumed = true
		items[idx].resumeSeq = d.inputs.Load()
	}
	return items
}

func (d *sessionDriver) resumeParked() {
	if !d.hasParkedTurns() || d.gate.Check(d.name).Reason != 0 {
		return
	}
	items := d.takeParked()
	for idx := range items {
		if err := d.queue.push(nil, items[idx], expiredWait()); err != nil {
			d.discard(items[idx], msgTurnParkLost, discardLost)
		}
	}
}

func (d *sessionDriver) discardParked(key messageKey, reason string) {
	items := d.clearParked()
	for idx := range items {
		d.discard(items[idx], key, reason)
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

func (d *sessionDriver) logStoppedParked() {
	items := d.clearParked()
	for idx := range items {
		logDiscard(d.name, items[idx], discardStopped)
	}
}

func (d *sessionDriver) discard(item queued, key messageKey, reason string) {
	logDiscard(d.name, item, reason)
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
