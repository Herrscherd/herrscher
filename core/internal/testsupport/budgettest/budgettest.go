// Package budgettest gives tests a context whose budget runs out after a set number of checks, to stop a bounded read partway through.
package budgettest

import (
	"context"
	"time"
)

// Countdown is a context that reports no error for its first checks calls to Err and context.Canceled after that.
type Countdown struct {
	checks int
}

// After returns a Countdown that lets checks calls to Err pass before it ends.
func After(checks int) *Countdown {
	return &Countdown{checks: checks}
}

// Deadline reports no deadline: the budget is counted in checks, not in time.
func (c *Countdown) Deadline() (time.Time, bool) {
	return time.Time{}, false
}

// Done returns nil, so a select on it waits only on its other cases.
func (c *Countdown) Done() <-chan struct{} {
	return nil
}

// Value carries no values.
func (c *Countdown) Value(any) any {
	return nil
}

// Err returns nil while checks remain and context.Canceled once they are spent.
func (c *Countdown) Err() error {
	if c.checks <= 0 {
		return context.Canceled
	}
	c.checks--
	return nil
}
