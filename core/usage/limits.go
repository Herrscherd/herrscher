package usage

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// LimitsTTL is how long the limits of an account are reused before the vendor is asked again.
const LimitsTTL = time.Minute

// LimitsStaleTTL is how long a good reading past LimitsTTL is still served while a fresh one loads.
const LimitsStaleTTL = 5 * time.Minute

// LimitsFailureTTL is how long a failed reading is reused, shorter than LimitsTTL.
const LimitsFailureTTL = 10 * time.Second

// The shortest and the longest time a reading of limits may be given.
const (
	MinLimitsTimeout = time.Second
	MaxLimitsTimeout = 5 * time.Minute
)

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
	Auth       AuthMode
	KeyHint    string
	Issuer     string
}

// AccountLimits is the limits of one account as they were read.
type AccountLimits struct {
	Vendor     string            `json:"vendor"`
	Account    string            `json:"account,omitempty"`
	Default    bool              `json:"default,omitempty"`
	Auth       AuthMode          `json:"authMode,omitzero"`
	Status     LimitsStatus      `json:"status"`
	ReadAt     time.Time         `json:"readAt"`
	Plan       string            `json:"plan,omitempty"`
	Limits     []contracts.Limit `json:"limits,omitempty"`
	Tally      *LocalTally       `json:"tally,omitempty"`
	Projects   []string          `json:"projects,omitempty"`
	Label      string            `json:"label,omitempty"`
	KeyHint    string            `json:"keyHint,omitempty"`
	Issuer     string            `json:"issuer,omitempty"`
	RenewedAt  time.Time         `json:"renewedAt,omitzero"`
	refused    bool
	credential string
}

// ProjectCount is the number of projects the account works on, the length of [AccountLimits.Projects].
func (e AccountLimits) ProjectCount() int {
	return len(e.Projects)
}

// Refused tells whether the vendor refused the credential of the account, which has expired or was revoked.
func (e AccountLimits) Refused() bool {
	return e.refused
}

// Spent reports whether a window of the whole account has no quota left.
func (e AccountLimits) Spent() bool {
	return e.Status == LimitsReady && slices.ContainsFunc(e.Limits, func(limit contracts.Limit) bool {
		return limit.Scope == "" && Remaining(limit) <= 0
	})
}

// LimitsCache reuses each account's limits for LimitsTTL and never reuses a refused reading.
type LimitsCache struct {
	Now      func() time.Time
	Timeout  time.Duration
	mu       sync.Mutex
	entries  map[AccountKey]AccountLimits
	failures map[AccountKey]AccountLimits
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

// Read returns the limits of each target in order, reusing the readings still fresh.
func (c *LimitsCache) Read(ctx context.Context, targets []Target) []AccountLimits {
	return c.readAll(ctx, targets, false)
}

// Known returns the limits of each target as the cache holds them, without asking any vendor. A target whose reading is too old or missing has no status.
func (c *LimitsCache) Known(targets []Target) []AccountLimits {
	now := c.Now()
	results := make([]AccountLimits, len(targets))
	for index := range targets {
		results[index] = c.knownOne(targets[index], now)
	}
	return results
}

func (c *LimitsCache) knownOne(target Target, now time.Time) AccountLimits {
	key := limitsKey{AccountKey: AccountKey{Vendor: target.Vendor, Account: string(target.Account)}, credential: target.Credential}
	reading, failure := c.cached(key)
	entry := AccountLimits{Vendor: target.Vendor, Account: string(target.Account), Default: target.Default}
	switch {
	case reading.isStaleServable(now):
		entry = reading
	case failureIsFresh(reading, failure, now):
		entry = failure
	}
	return entry.withTarget(target, now)
}

func (e AccountLimits) withTarget(target Target, now time.Time) AccountLimits {
	e.Auth = target.Auth
	e.KeyHint = target.KeyHint
	e.Issuer = target.Issuer
	e.RenewedAt = renewedAtFor(e.RenewedAt, target.Auth, now)
	return e
}

func renewedAtFor(renewedAt time.Time, auth AuthMode, now time.Time) time.Time {
	if auth == AuthKey || renewedAt.After(now) {
		return time.Time{}
	}
	return renewedAt
}

// ReadRecent is Read, but serves a stale good reading while it refreshes in the background.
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
	entry := c.readLimits(ctx, target, staleAllowed)
	return entry.withTarget(target, c.Now())
}

func (c *LimitsCache) readLimits(ctx context.Context, target Target, staleAllowed bool) AccountLimits {
	key := limitsKey{AccountKey: AccountKey{Vendor: target.Vendor, Account: string(target.Account)}, credential: target.Credential}
	now := c.Now()
	reading, failure := c.cached(key)
	if failureIsFresh(reading, failure, now) {
		if staleAllowed && reading.isStaleServable(now) {
			return reading
		}
		return failure
	}
	if !reading.ReadAt.IsZero() {
		age := now.Sub(reading.ReadAt)
		if age < LimitsTTL {
			return reading
		}
		if staleAllowed && age < LimitsStaleTTL {
			c.start(ctx, key, target)
			return reading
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

func failureIsFresh(reading, failure AccountLimits, now time.Time) bool {
	if failure.ReadAt.IsZero() || !failure.ReadAt.After(reading.ReadAt) {
		return false
	}
	return now.Sub(failure.ReadAt) < failure.reusableFor()
}

func (e AccountLimits) isStaleServable(now time.Time) bool {
	return !e.ReadAt.IsZero() && now.Sub(e.ReadAt) < LimitsStaleTTL
}

func limitsEntry(target Target, readAt time.Time, report contracts.LimitReport, err error) AccountLimits {
	entry := AccountLimits{
		Vendor:    target.Vendor,
		Account:   string(target.Account),
		Default:   target.Default,
		Status:    LimitsReady,
		ReadAt:    readAt,
		Plan:      report.Plan,
		Limits:    report.Limits,
		RenewedAt: report.RenewedAt,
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

func (c *LimitsCache) cached(key limitsKey) (AccountLimits, AccountLimits) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cachedLocked(key)
}

func (c *LimitsCache) cachedLocked(key limitsKey) (AccountLimits, AccountLimits) {
	var reading, failure AccountLimits
	if known, ok := c.entries[key.AccountKey]; ok && known.credential == key.credential {
		reading = known
	}
	if known, ok := c.failures[key.AccountKey]; ok && known.credential == key.credential {
		failure = known
	}
	return reading, failure
}

func (c *LimitsCache) store(key limitsKey, entry AccountLimits) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[AccountKey]AccountLimits)
	}
	if c.failures == nil {
		c.failures = make(map[AccountKey]AccountLimits)
	}
	entry.credential = key.credential
	reading, failure := c.cachedLocked(key)
	if reading.ReadAt.After(entry.ReadAt) || failure.ReadAt.After(entry.ReadAt) {
		return
	}
	known, hasReading := c.entries[key.AccountKey]
	switch {
	case !entry.refused && entry.Status != LimitsFailed:
		c.entries[key.AccountKey] = entry
		delete(c.failures, key.AccountKey)
	case entry.refused || (hasReading && known.credential != key.credential):
		delete(c.entries, key.AccountKey)
		c.failures[key.AccountKey] = entry
	default:
		c.failures[key.AccountKey] = entry
	}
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
