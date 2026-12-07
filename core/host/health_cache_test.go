package host

import (
	"context"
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
	now = now.Add(probeReuseFailing)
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
