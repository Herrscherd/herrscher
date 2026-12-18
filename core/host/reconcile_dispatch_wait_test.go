package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestReconcilingDeclaredBoundEndsTheWaitOnDispatchLock(t *testing.T) {
	h := newTestHub(t)
	h.dispatchMu.Lock()
	defer h.dispatchMu.Unlock()

	ran := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		_, err := h.reconciling(t.Context(), 30*time.Millisecond, func(context.Context) (contracts.Result, error) {
			ran <- struct{}{}
			return contracts.Result{}, nil
		})
		done <- err
	}()

	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("bounded command waiting on dispatchMu = %v, want context.DeadlineExceeded", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a bounded command ignored its declared bound while waiting on dispatchMu: the wait is unbounded")
	}
	select {
	case <-ran:
		t.Fatal("a bounded command ran without holding dispatchMu after its bound expired")
	default:
	}
}

func TestDispatchOfDeclaredBoundCommandEndsItsWaitOnDispatchLock(t *testing.T) {
	h := newTestHub(t)
	if err := h.reg.Add(mustCmd(contracts.New("probe", "bounded").Bound(30 * time.Millisecond).Do(func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, nil
	}))); err != nil {
		t.Fatal(err)
	}
	h.dispatchMu.Lock()
	defer h.dispatchMu.Unlock()

	done := make(chan error, 1)
	go func() {
		_, err := h.dispatchAuthorized(t.Context(), []string{"probe", "bounded"})
		done <- err
	}()

	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("declared command waiting on dispatchMu = %v, want context.DeadlineExceeded", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a declared command ignored its bound while waiting on dispatchMu: the dispatch does not apply it")
	}
}

func TestReconcilingWaitOnDispatchLockEndsWithItsContext(t *testing.T) {
	h := newTestHub(t)
	h.dispatchMu.Lock()
	defer h.dispatchMu.Unlock()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	ran := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		_, err := h.reconciling(ctx, 0, func(context.Context) (contracts.Result, error) {
			ran <- struct{}{}
			return contracts.Result{}, nil
		})
		done <- err
	}()

	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("reconciling waiting on dispatchMu = %v, want context.DeadlineExceeded", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("reconciling ignored its context while waiting on dispatchMu: the wait is unbounded")
	}
	select {
	case <-ran:
		t.Fatal("a command ran without holding dispatchMu after its wait expired")
	default:
	}
}
