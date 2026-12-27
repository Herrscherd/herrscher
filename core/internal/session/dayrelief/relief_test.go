package dayrelief

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

const window = 24 * time.Hour

type parkedTurns struct {
	parked  atomic.Bool
	resumed atomic.Int32
}

func (p *parkedTurns) relief() *Relief {
	return New(Needs{
		Now:    time.Now,
		After:  time.After,
		Window: window,
		Parked: p.parked.Load,
		Resume: func() { p.resumed.Add(1) },
	})
}

func (p *parkedTurns) requireResumed(t *testing.T, want int32) {
	t.Helper()
	synctest.Wait()
	if got := p.resumed.Load(); got != want {
		t.Fatalf("resumed %d times, want %d", got, want)
	}
}

func spentAgo(age time.Duration) func() (time.Time, bool) {
	spent := time.Now().Add(-age)
	return func() (time.Time, bool) { return spent, true }
}

func TestTheParkedTurnsAreRelaunchedWhenTheOldestSpendingLeavesTheDay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		turns := &parkedTurns{}
		turns.parked.Store(true)
		go turns.relief().Run(t.Context(), spentAgo(time.Hour))
		time.Sleep(window - time.Hour - time.Nanosecond)
		turns.requireResumed(t, 0)
		time.Sleep(time.Nanosecond)
		turns.requireResumed(t, 1)
	})
}

func TestASpendingThatAlreadyLeftTheDayIsWaitedForASecond(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		turns := &parkedTurns{}
		turns.parked.Store(true)
		go turns.relief().Run(t.Context(), spentAgo(2*window))
		time.Sleep(shortestWait - time.Nanosecond)
		turns.requireResumed(t, 0)
		time.Sleep(time.Nanosecond)
		turns.requireResumed(t, 1)
	})
}

func TestNothingIsRelaunchedWithoutAParkedTurnOrASpending(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		idle, unspent := &parkedTurns{}, &parkedTurns{}
		unspent.parked.Store(true)
		go idle.relief().Run(t.Context(), spentAgo(time.Hour))
		go unspent.relief().Run(t.Context(), func() (time.Time, bool) { return time.Time{}, false })
		time.Sleep(2 * window)
		idle.requireResumed(t, 0)
		unspent.requireResumed(t, 0)
	})
}

func TestATurnParkedLaterWakesTheRelief(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		turns := &parkedTurns{}
		relief := turns.relief()
		go relief.Run(t.Context(), spentAgo(0))
		time.Sleep(time.Hour)
		turns.parked.Store(true)
		relief.Wake()
		relief.Wake()
		time.Sleep(window - time.Hour)
		turns.requireResumed(t, 1)
	})
}

func TestDayReliefStopsWithTheDaemon(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		turns := &parkedTurns{}
		turns.parked.Store(true)
		ctx, cancel := context.WithCancel(t.Context())
		stopped := make(chan struct{})
		go func() {
			defer close(stopped)
			turns.relief().Run(ctx, spentAgo(time.Hour))
		}()
		synctest.Wait()
		cancel()
		<-stopped
	})
}
