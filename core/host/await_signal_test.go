package host

import (
	"context"
	"testing"
	"time"
)

func awaitSignal(t *testing.T, changed <-chan struct{}, what string, holds func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for !holds() {
		select {
		case <-changed:
		case <-ctx.Done():
			t.Fatalf("timed out waiting until %s", what)
		}
	}
}
