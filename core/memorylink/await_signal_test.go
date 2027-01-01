package memorylink

import (
	"context"
	"testing"
	"time"
)

const awaitLimit = 10 * time.Second

func awaitSignal[T any](t *testing.T, changed <-chan T, what string, holds func() bool) {
	t.Helper()
	if !holdsWithin(t, changed, awaitLimit, holds) {
		t.Fatalf("timed out waiting until %s", what)
	}
}

func holdsWithin[T any](t *testing.T, changed <-chan T, limit time.Duration, holds func() bool) bool {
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

func pollEvery(t *testing.T, every time.Duration) <-chan time.Time {
	t.Helper()
	ticker := time.NewTicker(every)
	t.Cleanup(ticker.Stop)
	return ticker.C
}
