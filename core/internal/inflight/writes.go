package inflight

import (
	"sync"
	"sync/atomic"
	"time"
)

// Writes counts the persistent writes a stop must wait for, within one grace counted from the first wait.
type Writes struct {
	group     Group
	grace     time.Duration
	parent    *Writes
	onOverrun func(grace time.Duration)
	overran   atomic.Bool
	mu        sync.Mutex
	expired   chan struct{}
	timer     *time.Timer
}

// NewWrites counts writes that a stop waits for during grace. The first write that outlives the grace, or begins after it, calls onOverrun, once.
func NewWrites(grace time.Duration, onOverrun func(grace time.Duration)) *Writes {
	return &Writes{grace: grace, onOverrun: onOverrun, expired: make(chan struct{})}
}

// Child counts its own writes, which its parent counts too.
func (w *Writes) Child() *Writes {
	child := NewWrites(w.grace, func(time.Duration) {})
	child.parent = w
	return child
}

// Begin counts one more write and returns the function that ends it.
func (w *Writes) Begin() func() {
	if closed(w.expired) {
		w.reportOverrun()
	}
	end := w.group.Begin()
	if w.parent == nil {
		return end
	}
	endParent := w.parent.Begin()
	return func() {
		end()
		endParent()
	}
}

// Pending returns how many writes have not ended.
func (w *Writes) Pending() int { return w.group.Pending() }

// Grace returns how long a stop waits for the writes.
func (w *Writes) Grace() time.Duration { return w.grace }

// Await waits for the writes until the grace, counted from the first call, is spent, and reports whether they all ended.
func (w *Writes) Await() bool {
	w.startGrace()
	if closedBefore(w.group.Settled(), w.expired) {
		return true
	}
	w.reportOverrun()
	return false
}

// Stop spends what is left of the grace: a write that begins afterwards is late.
func (w *Writes) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.timer != nil {
		w.timer.Stop()
	}
	w.expireLocked()
}

func (w *Writes) startGrace() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.timer == nil {
		w.timer = time.AfterFunc(w.grace, w.expire)
	}
}

func (w *Writes) expire() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.expireLocked()
}

func (w *Writes) expireLocked() {
	if !closed(w.expired) {
		close(w.expired)
	}
}

func (w *Writes) reportOverrun() {
	if w.overran.CompareAndSwap(false, true) {
		w.onOverrun(w.grace)
	}
}
