package healthcheck

import (
	"context"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/health"
)

const (
	probeReuseHealthy = 30 * time.Second
	probeReuseFailing = 5 * time.Second
)

type probeCache struct {
	now     func() time.Time
	mu      sync.Mutex
	entries map[string]*probeEntry
}

type probeEntry struct {
	slot     chan struct{}
	mu       sync.Mutex
	at       time.Time
	report   contracts.ProbeReport
	measured health.Measured
	filled   bool
}

func newProbeCache(now func() time.Time) *probeCache {
	return &probeCache{now: now, entries: make(map[string]*probeEntry)}
}

func (c *probeCache) entry(key string) *probeEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		entry = &probeEntry{slot: make(chan struct{}, 1)}
		c.entries[key] = entry
	}
	return entry
}

func (c *probeCache) memoAll(probes []health.Probe) []health.Probe {
	for index := range probes {
		probes[index].Run = c.memo(probeKey(probes[index].Check), probes[index].Run)
	}
	return probes
}

func probeKey(check health.Check) string {
	return check.Group.String() + "/" + check.Service()
}

func (c *probeCache) memo(key string, run probeRun) probeRun {
	return func(ctx context.Context, deep bool) (contracts.ProbeReport, health.Measured) {
		entry := c.entry(key)
		if report, measured, ok := entry.reused(c.now(), deep); ok {
			return report, measured
		}
		select {
		case entry.slot <- struct{}{}:
		case <-ctx.Done():
			return contracts.ProbeReport{}, health.Measured{}
		}
		defer func() { <-entry.slot }()
		if report, measured, ok := entry.reused(c.now(), deep); ok {
			return report, measured
		}
		report, measured := run(ctx, deep)
		if ctx.Err() == nil {
			entry.store(c.now(), report, measured)
		}
		return report, measured
	}
}

func (e *probeEntry) reused(now time.Time, deep bool) (contracts.ProbeReport, health.Measured, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if deep || !e.fresh(now) {
		return contracts.ProbeReport{}, health.Measured{}, false
	}
	return e.report, e.measured, true
}

func (e *probeEntry) store(readAt time.Time, report contracts.ProbeReport, measured health.Measured) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.at, e.report, e.measured, e.filled = readAt, report, measured, true
}

func (e *probeEntry) fresh(now time.Time) bool {
	if !e.filled {
		return false
	}
	reuse := probeReuseFailing
	if e.report.State == contracts.HealthOK {
		reuse = probeReuseHealthy
	}
	return now.Sub(e.at) < reuse
}

func reusedFor[Value any](reuse time.Duration, now func() time.Time, measure func() Value) func() Value {
	var (
		guard    sync.Mutex
		value    Value
		measured time.Time
		filled   bool
	)
	return func() Value {
		guard.Lock()
		defer guard.Unlock()
		if !filled || now().Sub(measured) >= reuse {
			value, measured, filled = measure(), now(), true
		}
		return value
	}
}
