package host

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/live"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/usage"
)

type dayClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []chan time.Time
	armed  chan time.Duration
}

func newManualClock(now time.Time) *dayClock {
	return &dayClock{now: now, armed: make(chan time.Duration, 16)}
}

func (c *dayClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *dayClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := make(chan time.Time, 1)
	c.timers = append(c.timers, ch)
	c.armed <- d
	return ch
}

func (c *dayClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	for _, ch := range c.timers {
		ch <- c.now
	}
	c.timers = nil
}

func awaitArmed(t *testing.T, clock *dayClock) time.Duration {
	t.Helper()
	select {
	case d := <-clock.armed:
		return d
	case <-time.After(5 * time.Second):
		t.Fatal("no day relief timer armed")
		return 0
	}
}

func assertNoArm(t *testing.T, clock *dayClock) {
	t.Helper()
	select {
	case d := <-clock.armed:
		t.Fatalf("day relief timer armed for %v, want none", d)
	case <-time.After(200 * time.Millisecond):
	}
}

func dayCapTable(t *testing.T, path string, gate budgetGate, clock *dayClock, oldest time.Time) (*sessionTable, *live.Session) {
	t.Helper()
	st := openParkingState(t, path, "s1")
	d, _ := recordedParkingDriver(st, gate)
	table := newSessionTable(clitext.NewMessages(), nil, nil)
	table.store = st
	table.relief = dayRelief{clock: clock, oldest: func() (time.Time, bool) { return oldest, true }, wake: make(chan struct{}, 1)}
	table.register(d)
	return table, d
}

func startDayRelief(t *testing.T, table *sessionTable) (context.CancelFunc, <-chan struct{}) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		table.runDayRelief(ctx)
		close(done)
	}()
	t.Cleanup(cancel)
	return cancel, done
}

func TestDayChangeRelaunchesTheDayCappedTurnAtTheBoundary(t *testing.T) {
	now := time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)
	clock := newManualClock(now)
	gate := &lockedGate{reason: pause.DayCost}
	table, d := dayCapTable(t, filepath.Join(t.TempDir(), "state.json"), gate, clock, now.Add(-time.Hour))
	keepRefusedTurn(t, d, "hello", pause.DayCost)
	startDayRelief(t, table)

	if got := awaitArmed(t, clock); got != usage.Range24h.Span()-time.Hour {
		t.Fatalf("timer armed for %v, want %v (oldest spend ages out at 24h)", got, usage.Range24h.Span()-time.Hour)
	}
	gate.set(0)
	clock.advance(usage.Range24h.Span() - time.Hour)
	if item := awaitItem(t, d); item.Event.Text != "hello" {
		t.Fatalf("relaunched %q, want hello", item.Event.Text)
	}
}

func TestDayChangeDoesNotRelaunchASessionCappedTurn(t *testing.T) {
	now := time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)
	clock := newManualClock(now)
	gate := &lockedGate{reason: pause.Cost}
	table, d := dayCapTable(t, filepath.Join(t.TempDir(), "state.json"), gate, clock, now.Add(-time.Hour))
	keepRefusedTurn(t, d, "hello", pause.Cost)
	startDayRelief(t, table)

	assertNoArm(t, clock)
	clock.advance(usage.Range24h.Span())
	expectNoItem(t, d)
	if got := keptTurns(d); got != 1 {
		t.Fatalf("session-capped turn kept = %d, want 1", got)
	}
}

func TestDayChangeKeepsTurnParkedWhileSessionCapStillTrips(t *testing.T) {
	now := time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)
	clock := newManualClock(now)
	gate := &lockedGate{reason: pause.DayCost}
	table, d := dayCapTable(t, filepath.Join(t.TempDir(), "state.json"), gate, clock, now.Add(-time.Hour))
	keepRefusedTurn(t, d, "hello", pause.DayCost)
	startDayRelief(t, table)

	awaitArmed(t, clock)
	gate.set(pause.Cost)
	clock.advance(usage.Range24h.Span())
	expectNoItem(t, d)
	if got := keptTurns(d); got != 1 {
		t.Fatalf("turn kept = %d, want 1 while the session cap trips", got)
	}
}

func TestRaiseAndDayChangeTogetherRelaunchOnce(t *testing.T) {
	now := time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)
	clock := newManualClock(now)
	gate := &lockedGate{reason: pause.DayCost}
	table, d := dayCapTable(t, filepath.Join(t.TempDir(), "state.json"), gate, clock, now.Add(-time.Hour))
	keepRefusedTurn(t, d, "hello", pause.DayCost)
	startDayRelief(t, table)

	awaitArmed(t, clock)
	gate.set(0)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			table.ResumeParkedTurn("s1")
		}()
	}
	clock.advance(usage.Range24h.Span())
	wg.Wait()
	awaitItem(t, d)
	time.Sleep(100 * time.Millisecond)
	expectNoItem(t, d)
}

func TestDayReliefStopsWithTheDaemon(t *testing.T) {
	now := time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)
	clock := newManualClock(now)
	gate := &lockedGate{reason: pause.DayCost}
	table, d := dayCapTable(t, filepath.Join(t.TempDir(), "state.json"), gate, clock, now.Add(-time.Hour))
	keepRefusedTurn(t, d, "hello", pause.DayCost)
	cancel, done := startDayRelief(t, table)

	awaitArmed(t, clock)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("day relief still running after the daemon stopped")
	}
}
