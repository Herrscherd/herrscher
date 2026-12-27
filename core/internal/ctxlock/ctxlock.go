// Package ctxlock is a lock whose wait ends with a context.
package ctxlock

import (
	"context"
	"sync"
)

// Mutex is a lock whose zero value is open.
type Mutex struct {
	once sync.Once
	slot chan struct{}
}

func (m *Mutex) ch() chan struct{} {
	m.once.Do(func() { m.slot = make(chan struct{}, 1) })
	return m.slot
}

// Lock waits until the lock is free, and takes it.
func (m *Mutex) Lock() {
	m.ch() <- struct{}{}
}

// TryLock takes the lock if it is free, and reports whether it did.
func (m *Mutex) TryLock() bool {
	select {
	case m.ch() <- struct{}{}:
		return true
	default:
		return false
	}
}

// LockContext waits until the lock is free and takes it, or returns the error of the context that ended first.
func (m *Mutex) LockContext(ctx context.Context) error {
	if m.TryLock() {
		return nil
	}
	select {
	case m.ch() <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Unlock frees the lock. It does nothing on one that is already free.
func (m *Mutex) Unlock() {
	select {
	case <-m.ch():
	default:
	}
}
