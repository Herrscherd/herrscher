package filelock

import (
	"context"
	"errors"
	"testing"
	"time"
)

var errDenied = errors.New("access refused")

func isDenied(err error) bool {
	return errors.Is(err, errDenied)
}

func denialsThen(denials int) func() (func(), lockState, error) {
	calls := 0
	return func() (func(), lockState, error) {
		calls++
		if calls <= denials {
			return nil, lockBusy, errDenied
		}
		return func() {}, lockHeld, nil
	}
}

func TestAPersistentRemovalDenialIsReturnedWithinItsLimit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	attempt := func() (func(), lockState, error) { return nil, lockBusy, errDenied }
	_, err := acquireRemovable(ctx, attempt, isDenied, 50*time.Millisecond)
	if !errors.Is(err, errDenied) {
		t.Fatalf("err = %v, want the refusal of access returned", err)
	}
	if ctx.Err() != nil {
		t.Fatalf("the refusal waited for the context: %v", ctx.Err())
	}
}

func TestAPassingRemovalDenialIsFollowedByTheLock(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	release, err := acquireRemovable(ctx, denialsThen(3), isDenied, time.Minute)
	if err != nil {
		t.Fatalf("err = %v, want the lock taken once the refusal passed", err)
	}
	if release == nil {
		t.Fatal("no release returned for the lock taken")
	}
}

func TestALockHeldByAnotherWaitsForTheContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	attempt := func() (func(), lockState, error) { return nil, lockBusy, nil }
	_, err := acquireRemovable(ctx, attempt, isDenied, 50*time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the context error: a lock held by another is not a refusal", err)
	}
}

var errLooped = errors.New("the attempt looped without the context ending")

func TestAStaleLockStopsWhenTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := 0
	attempt := func() (func(), lockState, error) {
		calls++
		if calls > 1000 {
			return nil, lockBusy, errLooped
		}
		return nil, lockStale, nil
	}
	_, err := acquireRemovable(ctx, attempt, isDenied, time.Second)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v after %d attempts, want context.Canceled before the attempts loop", err, calls)
	}
}
