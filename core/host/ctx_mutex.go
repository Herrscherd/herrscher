package host

import (
	"context"
	"sync"
)

type ctxMutex struct {
	once sync.Once
	slot chan struct{}
}

func (m *ctxMutex) ch() chan struct{} {
	m.once.Do(func() { m.slot = make(chan struct{}, 1) })
	return m.slot
}

func (m *ctxMutex) Lock() {
	m.ch() <- struct{}{}
}

func (m *ctxMutex) TryLock() bool {
	select {
	case m.ch() <- struct{}{}:
		return true
	default:
		return false
	}
}

func (m *ctxMutex) LockContext(ctx context.Context) error {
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

func (m *ctxMutex) Unlock() {
	select {
	case <-m.ch():
	default:
		panic("host: unlock of unlocked ctxMutex")
	}
}
