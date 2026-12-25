package healthcheck

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/health"
)

func countingRun(state contracts.HealthState, calls *int) probeRun {
	return func(context.Context, bool) (contracts.ProbeReport, health.Measured) {
		*calls++
		return contracts.ProbeReport{State: state}, health.Measured{}
	}
}

func TestProbeCacheReusesAHealthyReportUntilItExpires(t *testing.T) {
	now := time.Unix(0, 0)
	cache := newProbeCache(func() time.Time { return now })
	calls := 0
	run := cache.memo("backends/banyan", countingRun(contracts.HealthOK, &calls))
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
	run := cache.memo("backends/banyan", countingRun(contracts.HealthOff, &calls))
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
	run := cache.memo("backends/banyan", countingRun(contracts.HealthOK, &calls))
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
	run := cache.memo("backends/banyan", func(context.Context, bool) (contracts.ProbeReport, health.Measured) {
		close(started)
		<-release
		return contracts.ProbeReport{State: contracts.HealthOK}, health.Measured{}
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
	synctest.Test(t, func(t *testing.T) {
		now := time.Unix(0, 0)
		cache := newProbeCache(func() time.Time { return now })
		release := make(chan struct{})
		var calls atomic.Int32
		run := cache.memo("backends/banyan", func(context.Context, bool) (contracts.ProbeReport, health.Measured) {
			calls.Add(1)
			<-release
			return contracts.ProbeReport{State: contracts.HealthOK}, health.Measured{}
		})
		var callers sync.WaitGroup
		for range 2 {
			callers.Go(func() {
				run(context.Background(), false)
			})
		}
		synctest.Wait()
		during := calls.Load()
		close(release)
		callers.Wait()
		if during != 1 {
			t.Fatalf("probe runs = %d for two concurrent callers of one key, want 1", during)
		}
	})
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
