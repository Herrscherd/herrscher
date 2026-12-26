// Package ctxlock is a lock whose wait ends with a context.
package ctxlock

import (
	"context"
	"sync"
)

type Mutex struct {
	once sync.Once
	slot chan struct{}
}

func (m *Mutex) ch() chan struct{} {
	m.once.Do(func() { m.slot = make(chan struct{}, 1) })
	return m.slot
}

func (m *Mutex) Lock() {
	m.ch() <- struct{}{}
}

func (m *Mutex) TryLock() bool {
	select {
	case m.ch() <- struct{}{}:
		return true
	default:
		return false
	}
}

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

func (m *Mutex) Unlock() {
	select {
	case <-m.ch():
	default:
	}
}
