package host

import (
	"log/slog"
	"time"
)

type parkedTurn struct {
	item queued
	seq  uint64
}

func (d *sessionDriver) park(item queued) {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	d.parked = &parkedTurn{item: item, seq: d.inputs.Load()}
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

func (d *sessionDriver) takeParked() (queued, bool) {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	parked := d.parked
	if parked == nil {
		return queued{}, false
	}
	if parked.seq != d.inputs.Load() {
		d.parked = nil
		return queued{}, false
	}
	if d.gate.Check(d.name).Reason != 0 {
		return queued{}, false
	}
	d.parked = nil
	item := parked.item
	item.resumed = true
	item.resumeSeq = parked.seq
	return item, true
}

func (d *sessionDriver) resumeParked() {
	item, ok := d.takeParked()
	if !ok {
		return
	}
	if err := d.queue.push(nil, item, time.After(d.enqueueTimeout)); err != nil {
		slog.Warn("the parked turn cannot be resumed", "session", d.name, "err", err)
	}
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
