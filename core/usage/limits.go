package usage

import (
	"context"
	"errors"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// LimitsTTL is how long the limits of an account are reused before the vendor is asked
// again.
const LimitsTTL = time.Minute

// LimitsStaleTTL is how long a reading past LimitsTTL is still answered at once while a
// fresh one is read in the background.
const LimitsStaleTTL = 5 * time.Minute

// LimitsFailureTTL is how long a failed reading is reused, shorter than LimitsTTL.
const LimitsFailureTTL = 10 * time.Second

const limitsTimeout = 10 * time.Second

// LimitsStatus tells whether the limits of an account could be read.
type LimitsStatus int

// The outcomes of a limits read.
const (
	LimitsReady LimitsStatus = iota + 1
	LimitsUnavailable
	LimitsFailed
)

func limitsStatusNames() map[LimitsStatus]string {
	return map[LimitsStatus]string{
		LimitsReady:       "ready",
		LimitsUnavailable: "unavailable",
		LimitsFailed:      "failed",
	}
}

// String is the name of the status.
func (s LimitsStatus) String() string {
	return limitsStatusNames()[s]
}

// MarshalText writes the name of the status.
func (s LimitsStatus) MarshalText() ([]byte, error) {
	return marshalText("limits status", s, limitsStatusNames())
}

// UnmarshalText reads the name of the status.
func (s *LimitsStatus) UnmarshalText(text []byte) error {
	return unmarshalText("limits status", text, limitsStatusNames(), s)
}

// Target is one account a vendor can report the limits of.
type Target struct {
	Vendor     string
	Account    contracts.ProfileName
	Default    bool
	Read       contracts.LimitReader
	Access     contracts.ProbeAccess
	Credential string
}

// AccountLimits is the limits of one account as they were read.
type AccountLimits struct {
	Vendor     string            `json:"vendor"`
	Account    string            `json:"account,omitempty"`
	Default    bool              `json:"default,omitempty"`
	Status     LimitsStatus      `json:"status"`
	ReadAt     time.Time         `json:"readAt"`
	Plan       string            `json:"plan,omitempty"`
	Limits     []contracts.Limit `json:"limits,omitempty"`
	Tally      *LocalTally       `json:"tally,omitempty"`
	refused    bool
	credential string
}

// Refused tells whether the vendor refused the credential of the account, which has expired or was revoked.
func (e AccountLimits) Refused() bool {
	return e.refused
}

// LimitsCache reads each account once per LimitsTTL (LimitsFailureTTL after a failure), shares a reading in flight per credential, and never reuses a refused reading.
type LimitsCache struct {
	Now      func() time.Time
	Timeout  time.Duration
	mu       sync.Mutex
	entries  map[AccountKey]AccountLimits
	inflight map[limitsKey]*pendingRead
}

type limitsKey struct {
	AccountKey

	credential string
}

type pendingRead struct {
	done   chan struct{}
	report contracts.LimitReport
	err    error
}

func (c *LimitsCache) timeout() time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	return limitsTimeout
}

func (e AccountLimits) reusableFor() time.Duration {
	switch {
	case e.refused:
		return 0
	case e.Status == LimitsFailed:
		return LimitsFailureTTL
	}
	return LimitsTTL
}

func (e AccountLimits) servesStale() bool {
	return !e.refused && e.Status != LimitsFailed
}

// Read returns the limits of every target, in the order of the targets. Targets are
// read concurrently, and a reading still fresh is returned without asking the vendor.
func (c *LimitsCache) Read(ctx context.Context, targets []Target) []AccountLimits {
	return c.readAll(ctx, targets, false)
}

// ReadRecent is Read, except that a good reading past LimitsTTL but within
// LimitsStaleTTL is returned at once while the account is read again in the background.
func (c *LimitsCache) ReadRecent(ctx context.Context, targets []Target) []AccountLimits {
	return c.readAll(ctx, targets, true)
}

func (c *LimitsCache) readAll(ctx context.Context, targets []Target, staleAllowed bool) []AccountLimits {
	results := make([]AccountLimits, len(targets))
	var wg sync.WaitGroup
	for index := range targets {
		wg.Go(func() {
			results[index] = c.readOne(ctx, targets[index], staleAllowed)
		})
	}
	wg.Wait()
	return results
}

func (c *LimitsCache) readOne(ctx context.Context, target Target, staleAllowed bool) AccountLimits {
	key := limitsKey{AccountKey: AccountKey{Vendor: target.Vendor, Account: string(target.Account)}, credential: target.Credential}
	now := c.Now()
	c.mu.Lock()
	cached, ok := c.entries[key.AccountKey]
	c.mu.Unlock()
	if ok && cached.credential == key.credential {
		age := now.Sub(cached.ReadAt)
		if age < cached.reusableFor() {
			return cached
		}
		if staleAllowed && cached.servesStale() && age < LimitsStaleTTL {
			c.start(ctx, key, target)
			return cached
		}
	}
	readCtx, cancel := context.WithTimeout(ctx, c.timeout())
	defer cancel()
	report, err := c.readWithin(readCtx, key, target)
	if ctx.Err() != nil {
		return AccountLimits{Vendor: target.Vendor, Account: string(target.Account), Default: target.Default, Status: LimitsFailed, ReadAt: now}
	}
	entry := limitsEntry(target, now, report, err)
	c.store(key, entry)
	return entry
}

func limitsEntry(target Target, readAt time.Time, report contracts.LimitReport, err error) AccountLimits {
	entry := AccountLimits{
		Vendor:  target.Vendor,
		Account: string(target.Account),
		Default: target.Default,
		Status:  LimitsReady,
		ReadAt:  readAt,
		Plan:    report.Plan,
		Limits:  report.Limits,
	}
	switch {
	case errors.Is(err, contracts.ErrLimitsUnavailable):
		entry.Status = LimitsUnavailable
		entry.Limits = nil
	case err != nil:
		entry.Status = LimitsFailed
		entry.Limits = nil
	}
	entry.refused = errors.Is(err, contracts.ErrLimitsUnauthorized)
	return entry
}

func (c *LimitsCache) store(key limitsKey, entry AccountLimits) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[AccountKey]AccountLimits)
	}
	entry.credential = key.credential
	if known, ok := c.entries[key.AccountKey]; ok && (known.ReadAt.After(entry.ReadAt) || c.failureKeepsServable(known, entry)) {
		return
	}
	c.entries[key.AccountKey] = entry
}

func (c *LimitsCache) failureKeepsServable(known, failed AccountLimits) bool {
	return failed.Status == LimitsFailed && !failed.refused && known.credential == failed.credential && known.servesStale() && c.Now().Sub(known.ReadAt) < LimitsStaleTTL
}

func (c *LimitsCache) readWithin(ctx context.Context, key limitsKey, target Target) (contracts.LimitReport, error) {
	pending := c.start(ctx, key, target)
	select {
	case <-pending.done:
		return pending.report, pending.err
	case <-ctx.Done():
		return contracts.LimitReport{}, ctx.Err()
	}
}

func (c *LimitsCache) start(ctx context.Context, key limitsKey, target Target) *pendingRead {
	c.mu.Lock()
	defer c.mu.Unlock()
	if pending, ok := c.inflight[key]; ok {
		return pending
	}
	if c.inflight == nil {
		c.inflight = make(map[limitsKey]*pendingRead)
	}
	pending := &pendingRead{done: make(chan struct{})}
	c.inflight[key] = pending
	readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.timeout())
	go func() {
		defer cancel()
		pending.report, pending.err = target.Read(readCtx, target.Access)
		c.store(key, limitsEntry(target, c.Now(), pending.report, pending.err))
		c.mu.Lock()
		delete(c.inflight, key)
		c.mu.Unlock()
		close(pending.done)
	}()
	return pending
}
