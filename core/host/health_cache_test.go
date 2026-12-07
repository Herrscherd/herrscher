package host

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/health"
)

func countingRun(state contracts.HealthState, calls *int) runFunc {
	return func(context.Context, bool) (contracts.ProbeReport, health.Facts) {
		*calls++
		return contracts.ProbeReport{State: state}, health.Facts{}
	}
}

func TestProbeCacheReusesAHealthyReportUntilItExpires(t *testing.T) {
	now := time.Unix(0, 0)
	cache := newProbeCache(func() time.Time { return now })
	calls := 0
	run := cache.memo("backends/claude", countingRun(contracts.HealthOK, &calls))
	run(context.Background(), false)
	now = now.Add(probeReuseHealthy - time.Second)
	run(context.Background(), false)
	if calls != 1 {
		t.Fatalf("probe runs within reuse = %d, want 1", calls)
	}
	now = now.Add(time.Second)
	run(context.Background(), false)
	if calls != 2 {
		t.Fatalf("probe runs after reuse = %d, want 2", calls)
	}
}

func TestProbeCacheRetriesAFailingReportSooner(t *testing.T) {
	now := time.Unix(0, 0)
	cache := newProbeCache(func() time.Time { return now })
	calls := 0
	run := cache.memo("backends/claude", countingRun(contracts.HealthOff, &calls))
	run(context.Background(), false)
	now = time.Unix(0, 0).Add(4 * time.Second)
	run(context.Background(), false)
	if calls != 1 {
		t.Fatalf("probe runs of a failing report at +4s = %d, want the cached report", calls)
	}
	now = time.Unix(0, 0).Add(5 * time.Second)
	run(context.Background(), false)
	if calls != 2 {
		t.Fatalf("probe runs after the failing reuse = %d, want 2", calls)
	}
}

func TestProbeCacheDeepRunAlwaysProbes(t *testing.T) {
	now := time.Unix(0, 0)
	cache := newProbeCache(func() time.Time { return now })
	calls := 0
	run := cache.memo("backends/claude", countingRun(contracts.HealthOK, &calls))
	run(context.Background(), false)
	run(context.Background(), true)
	if calls != 2 {
		t.Fatalf("probe runs with a deep run = %d, want 2", calls)
	}
}

func TestProbeCacheNonDeepCallGivesUpWhenItsContextEndsBehindADeepRun(t *testing.T) {
	now := time.Unix(0, 0)
	cache := newProbeCache(func() time.Time { return now })
	started, release := make(chan struct{}), make(chan struct{})
	run := cache.memo("backends/claude", func(context.Context, bool) (contracts.ProbeReport, health.Facts) {
		close(started)
		<-release
		return contracts.ProbeReport{State: contracts.HealthOK}, health.Facts{}
	})
	deepDone := make(chan struct{})
	go func() {
		defer close(deepDone)
		run(context.Background(), true)
	}()
	t.Cleanup(func() {
		close(release)
		<-deepDone
	})
	<-started

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		run(ctx, false)
	}()
	select {
	case <-answered:
	case <-time.After(5 * time.Second):
		t.Fatal("a call whose context ended waited for the deep run to finish")
	}
}

func TestProbeCacheRunsOneProbeAtATimeForAKey(t *testing.T) {
	now := time.Unix(0, 0)
	cache := newProbeCache(func() time.Time { return now })
	entered, release := make(chan struct{}, 2), make(chan struct{})
	var calls atomic.Int32
	run := cache.memo("backends/claude", func(context.Context, bool) (contracts.ProbeReport, health.Facts) {
		calls.Add(1)
		entered <- struct{}{}
		<-release
		return contracts.ProbeReport{State: contracts.HealthOK}, health.Facts{}
	})
	var callers sync.WaitGroup
	for range 2 {
		callers.Go(func() {
			run(context.Background(), false)
		})
	}
	<-entered
	select {
	case <-entered:
		t.Fatal("two probes of one key ran at once")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	callers.Wait()
	if got := calls.Load(); got != 1 {
		t.Fatalf("probe runs = %d for two concurrent callers of one key, want 1", got)
	}
}

func TestReusedForMeasuresOncePerWindow(t *testing.T) {
	now := time.Unix(0, 0)
	measures := 0
	value := reusedFor(time.Minute, func() time.Time { return now }, func() int { measures++; return measures })
	value()
	value()
	now = now.Add(time.Minute)
	if got := value(); got != 2 || measures != 2 {
		t.Fatalf("value = %d after %d measures, want a second measure once the window passed", got, measures)
	}
}
