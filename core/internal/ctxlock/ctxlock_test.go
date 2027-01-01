package ctxlock

import (
	"context"
	"errors"
	"testing"
)

func TestMutexLockContextGivesUpWhenHeld(t *testing.T) {
	var m Mutex
	m.Lock()
	defer m.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := m.LockContext(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("LockContext on a held mutex = %v, want context.Canceled", err)
	}
}

func TestMutexLockContextAcquiresWhenFree(t *testing.T) {
	var m Mutex
	if err := m.LockContext(context.Background()); err != nil {
		t.Fatalf("LockContext on a free mutex = %v", err)
	}
	if m.TryLock() {
		t.Fatal("TryLock succeeded while LockContext held the mutex")
	}
	m.Unlock()
	if !m.TryLock() {
		t.Fatal("TryLock failed after Unlock")
	}
	m.Unlock()
}
