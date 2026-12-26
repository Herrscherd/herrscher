package host

import (
	"context"
	"time"
)

func (t *sessionTable) keptTurnsAbandonment(name string) func(context.Context) {
	driver := t.Lookup(name)
	if driver == nil {
		return func(context.Context) {}
	}
	return driver.Backlog.AbandonKept()
}

func (t *sessionTable) TurnStartedAt(name string) (time.Time, bool) {
	driver := t.Lookup(name)
	if driver == nil {
		return time.Time{}, false
	}
	return driver.Engine.StartedAt()
}

func (t *sessionTable) ResumeParkedTurn(name string) {
	if t.store != nil {
		if sess, ok := t.store.FindSession(name); !ok || sess.Archived {
			return
		}
	}
	if driver := t.Lookup(name); driver != nil {
		driver.Backlog.Resume()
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
