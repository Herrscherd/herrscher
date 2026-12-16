package host

import (
	"context"
	"testing"
	"time"
)

const awaitLimit = 10 * time.Second

func awaitSignal(t *testing.T, changed <-chan struct{}, what string, holds func() bool) {
	t.Helper()
	if !holdsWithin(t, changed, awaitLimit, holds) {
		t.Fatalf("timed out waiting until %s", what)
	}
}

func holdsWithin(t *testing.T, changed <-chan struct{}, limit time.Duration, holds func() bool) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	for !holds() {
		select {
		case <-changed:
		case <-ctx.Done():
			return false
		}
	}
	return true
}

func pollEvery(t *testing.T, every time.Duration) <-chan struct{} {
	t.Helper()
	ticker := time.NewTicker(every)
	beats := make(chan struct{}, 1)
	stop := make(chan struct{})
	t.Cleanup(func() {
		close(stop)
		ticker.Stop()
	})
	go func() {
		for {
			select {
			case <-ticker.C:
				select {
				case beats <- struct{}{}:
				default:
				}
			case <-stop:
				return
			}
		}
	}()
	return beats
}
