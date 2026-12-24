package sessionforge

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRefreshLockGivesUpTheWaitWhenItsContextEnds(t *testing.T) {
	locks := newSessionLocks()
	release, err := locks.acquire(t.Context(), "alpha")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := locks.acquire(ctx, "alpha"); !errors.Is(err, context.Canceled) {
		t.Fatalf("acquire behind a held refresh with a cancelled context = %v, want context.Canceled", err)
	}
}

func TestRefreshLockIsAvailableAgainOnceReleased(t *testing.T) {
	locks := newSessionLocks()
	release, err := locks.acquire(t.Context(), "alpha")
	if err != nil {
		t.Fatal(err)
	}
	release()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	again, err := locks.acquire(ctx, "alpha")
	if err != nil {
		t.Fatalf("acquire after release = %v, want the lock free", err)
	}
	again()
}
