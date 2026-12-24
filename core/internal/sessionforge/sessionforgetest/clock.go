package sessionforgetest

import (
	"sync"
	"time"
)

// Clock is a clock a test moves by hand. A wait that is already over fires at once, the others never do.
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

// NewClock returns a clock stopped at now.
func NewClock(now time.Time) *Clock {
	return &Clock{now: now}
}

// Now returns the time the test set.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance moves the clock by step.
func (c *Clock) Advance(step time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(step)
}

// After fires at once when wait is not positive, and never otherwise.
func (c *Clock) After(wait time.Duration) <-chan time.Time {
	fired := make(chan time.Time, 1)
	if wait <= 0 {
		fired <- c.Now()
	}
	return fired
}
