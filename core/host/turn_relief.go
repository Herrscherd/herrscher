package host

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/prwatch"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/usage"
)

const minDayReliefWait = time.Second

type dayRelief struct {
	clock  prwatch.Clock
	oldest func() (time.Time, bool)
	wake   chan struct{}
}

func newDayRelief() dayRelief {
	return dayRelief{clock: prwatch.SystemClock(), wake: make(chan struct{}, 1)}
}

func (t *sessionTable) wakeDayRelief() {
	select {
	case t.relief.wake <- struct{}{}:
	default:
	}
}

func (t *sessionTable) hasRelaunchableDayParked() bool {
	t.mu.Lock()
	drivers := make([]*sessionDriver, 0, len(t.m))
	for _, driver := range t.m {
		drivers = append(drivers, driver)
	}
	t.mu.Unlock()
	for _, driver := range drivers {
		if driver.backlog.ResumableAfter(pause.DayCost) {
			return true
		}
	}
	return false
}

func (t *sessionTable) dayReliefWait() (time.Duration, bool) {
	if t.store == nil || t.relief.oldest == nil || !t.hasRelaunchableDayParked() {
		return 0, false
	}
	oldest, ok := t.relief.oldest()
	if !ok {
		return 0, false
	}
	wait := oldest.Add(usage.Range24h.Span()).Sub(t.relief.clock.Now())
	return max(wait, minDayReliefWait), true
}

func (t *sessionTable) runDayRelief(ctx context.Context) {
	for {
		var due <-chan time.Time
		if wait, armed := t.dayReliefWait(); armed {
			due = t.relief.clock.After(wait)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.relief.wake:
		case <-due:
			t.resumeParkedTurns()
		}
	}
}
