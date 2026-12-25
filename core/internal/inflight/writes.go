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

// NewWrites counts writes that a stop waits for during grace.
func NewWrites(grace time.Duration) *Writes {
	return &Writes{grace: grace, expired: make(chan struct{})}
}

// Child counts its own writes, which its parent counts too.
func (w *Writes) Child() *Writes {
	child := NewWrites(w.grace)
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

// Await waits for the writes until the grace, counted from the first call, is spent. The first write that outlives the grace, or begins after it, is told once to the first waiter, through its onOverrun.
func (w *Writes) Await(onOverrun func(grace time.Duration)) {
	w.startGrace(onOverrun)
	if !closedBefore(w.group.Settled(), w.expired) {
		w.reportOverrun()
	}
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

func (w *Writes) startGrace(onOverrun func(grace time.Duration)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.timer == nil {
		w.onOverrun = onOverrun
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
	if tell := w.waiter(); tell != nil && w.overran.CompareAndSwap(false, true) {
		tell(w.grace)
	}
}

func (w *Writes) waiter() func(grace time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.onOverrun
}
