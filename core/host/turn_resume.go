package host

import (
	"context"
	"time"
)

func (d *sessionDriver) openTurn(started time.Time) {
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

func (t *sessionTable) keptTurnsAbandonment(name string) func(context.Context) {
	driver := t.lookup(name)
	if driver == nil {
		return func(context.Context) {}
	}
	return driver.backlog.AbandonKept()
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
		driver.backlog.Resume()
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
