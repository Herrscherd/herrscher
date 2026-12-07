package host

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
	rtkReuse          = 5 * time.Minute
)

type probeCache struct {
	now     func() time.Time
	mu      sync.Mutex
	entries map[string]*probeEntry
}

type probeEntry struct {
	mu     sync.Mutex
	at     time.Time
	report contracts.ProbeReport
	facts  health.Facts
	filled bool
}

func newProbeCache(now func() time.Time) *probeCache {
	return &probeCache{now: now}
}

func (c *probeCache) entry(key string) *probeEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]*probeEntry)
	}
	entry, ok := c.entries[key]
	if !ok {
		entry = &probeEntry{}
		c.entries[key] = entry
	}
	return entry
}

func (c *probeCache) memoAll(probes []health.Probe) []health.Probe {
	if c == nil {
		return probes
	}
	for index := range probes {
		probes[index].Run = c.memo(probeKey(probes[index].Check), probes[index].Run)
	}
	return probes
}

func probeKey(check health.Check) string {
	return check.Group.String() + "/" + check.Service()
}

func (c *probeCache) memo(key string, run runFunc) runFunc {
	return func(ctx context.Context, deep bool) (contracts.ProbeReport, health.Facts) {
		entry := c.entry(key)
		entry.mu.Lock()
		defer entry.mu.Unlock()
		if !deep && entry.fresh(c.now()) {
			return entry.report, entry.facts
		}
		report, facts := run(ctx, deep)
		if ctx.Err() == nil {
			entry.at, entry.report, entry.facts, entry.filled = c.now(), report, facts, true
		}
		return report, facts
	}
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
