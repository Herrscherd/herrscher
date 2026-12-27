// Package dayrelief relaunches the turns a daily spending cap keeps parked, once the oldest spending has
// left the day the cap covers.
package dayrelief

import (
	"context"
	"time"
)

const shortestWait = time.Second

// Needs is what a relief asks of its host. Parked reports whether a turn waits for the day to pass, and
// Window is how long a spending counts.
type Needs struct {
	Now    func() time.Time
	After  func(wait time.Duration) <-chan time.Time
	Window time.Duration
	Parked func() bool
	Resume func()
}

// Relief waits for the day to pass.
type Relief struct {
	needs Needs
	wake  chan struct{}
}

// New returns a relief that waits for nothing before Run.
func New(needs Needs) *Relief {
	return &Relief{needs: needs, wake: make(chan struct{}, 1)}
}

// Wake tells the relief that the parked turns changed.
func (r *Relief) Wake() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// Run relaunches the parked turns each time a spending leaves the window, until ctx ends. Oldest returns
// the date of the oldest spending that still counts, and false when there is none.
func (r *Relief) Run(ctx context.Context, oldest func() (time.Time, bool)) {
	for {
		var due <-chan time.Time
		if wait, armed := r.wait(oldest); armed {
			due = r.needs.After(wait)
		}
		select {
		case <-ctx.Done():
			return
		case <-r.wake:
		case <-due:
			r.needs.Resume()
		}
	}
}

func (r *Relief) wait(oldest func() (time.Time, bool)) (time.Duration, bool) {
	if !r.needs.Parked() {
		return 0, false
	}
	spent, found := oldest()
	if !found {
		return 0, false
	}
	return max(spent.Add(r.needs.Window).Sub(r.needs.Now()), shortestWait), true
}
