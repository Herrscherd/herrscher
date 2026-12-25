package inflight

import (
	"context"
	"time"
)

// Window bounds a series of waits: they share its budget, and a wait that starts once the budget is spent still gets what is left of its grace.
type Window struct {
	spent <-chan struct{}
	ends  <-chan struct{}
}

// NewWindow opens a window of budget that a late wait can stretch up to grace. The caller must call the returned function.
func NewWindow(budget, grace time.Duration) (Window, context.CancelFunc) {
	spent, cancelSpent := context.WithTimeout(context.Background(), budget)
	ends, cancelEnds := context.WithTimeout(context.Background(), grace)
	return Window{spent: spent.Done(), ends: ends.Done()}, func() {
		cancelSpent()
		cancelEnds()
	}
}

// Finished waits for done and reports whether it closed within the window.
func (w Window) Finished(done <-chan struct{}) bool {
	if closed(done) {
		return true
	}
	if closed(w.spent) {
		return closedBefore(done, w.ends)
	}
	return closedBefore(done, w.spent)
}

// Settled waits for every group in turn and reports whether they all settled within the window.
func (w Window) Settled(groups ...*Group) bool {
	for _, group := range groups {
		if !w.Finished(group.Settled()) {
			return false
		}
	}
	return true
}

func closedBefore(done, limit <-chan struct{}) bool {
	select {
	case <-done:
		return true
	case <-limit:
		return closed(done)
	}
}

func closed(signal <-chan struct{}) bool {
	select {
	case <-signal:
		return true
	default:
		return false
	}
}
