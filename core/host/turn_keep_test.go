package host

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/usage"
)

type lockedGate struct {
	mu     sync.Mutex
	reason pause.Reason
}

func (g *lockedGate) Check(string) manager.BudgetCheck {
	g.mu.Lock()
	defer g.mu.Unlock()
	return manager.BudgetCheck{Reason: g.reason}
}

func (g *lockedGate) set(reason pause.Reason) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.reason = reason
}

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

func awaitItem(t *testing.T, d *sessionDriver) queued {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if item, ok := d.queue.Take(); ok {
			return item
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("no turn relaunched")
	return queued{}
}

func expectNoItem(t *testing.T, d *sessionDriver) {
	t.Helper()
	if item, ok := d.queue.Take(); ok {
		t.Fatalf("turn %q relaunched, want none", item.ev.Text)
	}
}

func recordedParkingDriver(kept parkedturns.Store, gate budgetGate) (*sessionDriver, *sinkRecorder) {
	needs, sink := recordedParkingNeeds(kept, gate)
	return testDriver(needs), sink
}

func recordedParkingNeeds(kept parkedturns.Store, gate budgetGate) (driverNeeds, *sinkRecorder) {
	sink := &sinkRecorder{}
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	return driverNeeds{
		name:      "s1",
		following: followedBy(contracts.GatewaySet{Gateway: sink, Reader: sink}),
		link:      bridgelink.New(toBridge, fromBridge),
		gate:      gate,
		kept:      kept,
	}, sink
}

func dayCapTable(t *testing.T, path string, gate budgetGate, clock *dayClock, oldest time.Time) (*sessionTable, *sessionDriver) {
	t.Helper()
	st := openParkingState(t, path, "s1")
	d, _ := recordedParkingDriver(st, gate)
	table := newSessionTable(clitext.NewMessages(), nil, nil)
	table.store = st
	table.relief = dayRelief{clock: clock, oldest: func() (time.Time, bool) { return oldest, true }, wake: make(chan struct{}, 1)}
	table.register("s1", d)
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

func TestParkedTurnsSurviveADaemonRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	gate := &lockedGate{reason: pause.Cost}
	first, _, _ := parkingDriverOn(openParkingState(t, path, "s1"), "s1", gate)
	for _, text := range []string{"one", "two", "three"} {
		first.park(inputItem(text), pause.Cost)
	}

	restarted, _, _ := parkingDriverOn(openParkingState(t, path, "s1"), "s1", gate)
	restarted.resumeParked()
	expectNoItem(t, restarted)
	if got := len(restarted.parked.All()); got != 3 {
		t.Fatalf("kept turns after restart = %d, want 3", got)
	}

	gate.set(0)
	restarted.resumeParked()
	for _, want := range []string{"one", "two", "three"} {
		item := awaitItem(t, restarted)
		if item.ev.Text != want || !item.resumed {
			t.Fatalf("relaunched %q (resumed %v), want %q next", item.ev.Text, item.resumed, want)
		}
	}
}

func TestRestartKeepsTheBoundOfKeptTurns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	gate := &lockedGate{reason: pause.Cost}
	first, _, _ := parkingDriverOn(openParkingState(t, path, "s1"), "s1", gate)
	for range parkedturns.Limit {
		first.park(inputItem("kept"), pause.Cost)
	}
	restarted, _, _ := parkingDriverOn(openParkingState(t, path, "s1"), "s1", gate)
	if restarted.park(inputItem("overflow"), pause.Cost) {
		t.Fatal("a turn beyond the bound is kept after a restart")
	}
	if got := len(restarted.parked.All()); got != parkedturns.Limit {
		t.Fatalf("kept turns after restart = %d, want %d", got, parkedturns.Limit)
	}
}

func TestRelaunchedTurnIsNotRelaunchedAgainWhileLive(t *testing.T) {
	d, _, _ := newParkingDriver(t, &lockedGate{})
	d.park(inputItem("hello"), pause.Cost)
	d.resumeParked()
	d.resumeParked()
	awaitItem(t, d)
	expectNoItem(t, d)
}

func TestTurnNotAcceptedBeforeACrashIsRelaunchedOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	gate := &lockedGate{reason: pause.Cost}
	first, _, _ := parkingDriverOn(openParkingState(t, path, "s1"), "s1", gate)
	first.park(inputItem("hello"), pause.Cost)
	gate.set(0)
	first.resumeParked()
	awaitItem(t, first)

	restarted, _, _ := parkingDriverOn(openParkingState(t, path, "s1"), "s1", gate)
	restarted.resumeParked()
	if item := awaitItem(t, restarted); item.ev.Text != "hello" {
		t.Fatalf("relaunched %q after the crash, want hello", item.ev.Text)
	}
	restarted.resumeParked()
	expectNoItem(t, restarted)
}

func TestAcceptedTurnIsNotRelaunchedAfterARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	gate := &lockedGate{reason: pause.Cost}
	first, _, _ := parkingDriverOn(openParkingState(t, path, "s1"), "s1", gate)
	first.park(inputItem("hello"), pause.Cost)
	gate.set(0)
	first.resumeParked()
	item := awaitItem(t, first)
	first.settleParked(item)

	restarted, _, _ := parkingDriverOn(openParkingState(t, path, "s1"), "s1", gate)
	restarted.resumeParked()
	expectNoItem(t, restarted)
	if got := len(restarted.parked.All()); got != 0 {
		t.Fatalf("accepted turn still kept after restart: %d", got)
	}
}

func TestClosedSessionNoticesItsKeptTurns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := openParkingState(t, path, "s1")
	gate := &lockedGate{reason: pause.Cost}
	d, sink := recordedParkingDriver(st, gate)
	table := newSessionTable(clitext.NewMessages(), nil, nil)
	table.store = st
	table.register("s1", d)
	d.park(inputItem("hello"), pause.Cost)

	notifyKept := table.keptTurnsAbandonment("s1")
	table.unregister("s1", d)
	if _, err := st.RemoveSession("s1"); err != nil {
		t.Fatalf("RemoveSession: %v", err)
	}
	notifyKept(context.Background())

	sink.mu.Lock()
	defer sink.mu.Unlock()
	var abandoned []string
	for _, e := range sink.emitted {
		if e.T == eventwire.EventAbandoned {
			abandoned = append(abandoned, e.Text)
		}
	}
	if len(abandoned) != 1 || abandoned[0] != "hello" {
		t.Fatalf("abandoned notices = %q, want [hello]", abandoned)
	}
	if got := st.ParkedTurns("s1"); len(got) != 0 {
		t.Fatalf("kept turns of a closed session = %d, want 0", len(got))
	}
}

func TestDayChangeRelaunchesTheDayCappedTurnAtTheBoundary(t *testing.T) {
	now := time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)
	clock := newManualClock(now)
	gate := &lockedGate{reason: pause.DayCost}
	table, d := dayCapTable(t, filepath.Join(t.TempDir(), "state.json"), gate, clock, now.Add(-time.Hour))
	d.park(inputItem("hello"), pause.DayCost)
	startDayRelief(t, table)

	if got := awaitArmed(t, clock); got != usage.Range24h.Span()-time.Hour {
		t.Fatalf("timer armed for %v, want %v (oldest spend ages out at 24h)", got, usage.Range24h.Span()-time.Hour)
	}
	gate.set(0)
	clock.advance(usage.Range24h.Span() - time.Hour)
	if item := awaitItem(t, d); item.ev.Text != "hello" {
		t.Fatalf("relaunched %q, want hello", item.ev.Text)
	}
}

func TestDayChangeDoesNotRelaunchASessionCappedTurn(t *testing.T) {
	now := time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)
	clock := newManualClock(now)
	gate := &lockedGate{reason: pause.Cost}
	table, d := dayCapTable(t, filepath.Join(t.TempDir(), "state.json"), gate, clock, now.Add(-time.Hour))
	d.park(inputItem("hello"), pause.Cost)
	startDayRelief(t, table)

	assertNoArm(t, clock)
	clock.advance(usage.Range24h.Span())
	expectNoItem(t, d)
	if got := len(d.parked.All()); got != 1 {
		t.Fatalf("session-capped turn kept = %d, want 1", got)
	}
}

func TestDayChangeKeepsTurnParkedWhileSessionCapStillTrips(t *testing.T) {
	now := time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)
	clock := newManualClock(now)
	gate := &lockedGate{reason: pause.DayCost}
	table, d := dayCapTable(t, filepath.Join(t.TempDir(), "state.json"), gate, clock, now.Add(-time.Hour))
	d.park(inputItem("hello"), pause.DayCost)
	startDayRelief(t, table)

	awaitArmed(t, clock)
	gate.set(pause.Cost)
	clock.advance(usage.Range24h.Span())
	expectNoItem(t, d)
	if got := len(d.parked.All()); got != 1 {
		t.Fatalf("turn kept = %d, want 1 while the session cap trips", got)
	}
}

func TestRaiseAndDayChangeTogetherRelaunchOnce(t *testing.T) {
	now := time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)
	clock := newManualClock(now)
	gate := &lockedGate{reason: pause.DayCost}
	table, d := dayCapTable(t, filepath.Join(t.TempDir(), "state.json"), gate, clock, now.Add(-time.Hour))
	d.park(inputItem("hello"), pause.DayCost)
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
	d.park(inputItem("hello"), pause.DayCost)
	cancel, done := startDayRelief(t, table)

	awaitArmed(t, clock)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("day relief still running after the daemon stopped")
	}
}
