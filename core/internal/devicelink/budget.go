package devicelink

import (
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/devices"
)

const (
	maxPreAuthConns     = 16
	pairingBurst        = 10
	pairingRefillEvery  = 6 * time.Second
	renewalDeviceBurst  = 3
	renewalDeviceRefill = 10 * time.Minute
	renewalGuardBurst   = 30
	renewalGuardRefill  = time.Minute
)

type preAuthSlots chan struct{}

func newPreAuthSlots() preAuthSlots {
	return make(preAuthSlots, maxPreAuthConns)
}

func (s preAuthSlots) take() (func(), bool) {
	select {
	case s <- struct{}{}:
	default:
		return nil, false
	}
	var once sync.Once
	return func() { once.Do(func() { <-s }) }, true
}

type refillBudget struct {
	mu     sync.Mutex
	tokens float64
	last   time.Time
	burst  int
	every  time.Duration
}

func newRefillBudget(burst int, every time.Duration) *refillBudget {
	return &refillBudget{tokens: float64(burst), burst: burst, every: every}
}

func (b *refillBudget) take(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill(now)
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func (b *refillBudget) available(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill(now)
	return b.tokens >= 1
}

func (b *refillBudget) fullAt(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill(now)
	return b.tokens >= float64(b.burst)
}

func (b *refillBudget) refill(now time.Time) {
	elapsed := max(now.Sub(b.last), 0)
	b.tokens = min(float64(b.burst), b.tokens+elapsed.Seconds()/b.every.Seconds())
	b.last = now
}

type renewalLimiter struct {
	mu      sync.Mutex
	guard   *refillBudget
	devices map[devices.DeviceID]*refillBudget
}

func newRenewalLimiter() *renewalLimiter {
	return &renewalLimiter{
		guard:   newRefillBudget(renewalGuardBurst, renewalGuardRefill),
		devices: make(map[devices.DeviceID]*refillBudget),
	}
}

func (l *renewalLimiter) take(deviceID devices.DeviceID, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.forgetFull(now)
	budget, tracked := l.devices[deviceID]
	if !tracked {
		budget = newRefillBudget(renewalDeviceBurst, renewalDeviceRefill)
	}
	if !budget.available(now) || !l.guard.available(now) {
		return false
	}
	budget.take(now)
	l.guard.take(now)
	l.devices[deviceID] = budget
	return true
}

func (l *renewalLimiter) forgetFull(now time.Time) {
	for deviceID, budget := range l.devices {
		if budget.fullAt(now) {
			delete(l.devices, deviceID)
		}
	}
}
