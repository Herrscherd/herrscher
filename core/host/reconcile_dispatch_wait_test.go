package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestReconcilingWaitOnDispatchLockEndsWithItsContext(t *testing.T) {
	h := newTestHub(t)
	h.dispatchMu.Lock()
	defer h.dispatchMu.Unlock()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	ran := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		_, err := h.reconciling(ctx, func() (contracts.Result, error) {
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
