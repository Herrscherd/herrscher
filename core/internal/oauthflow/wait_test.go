package oauthflow

import (
	"testing"
	"time"
)

func within[T any](t *testing.T, events <-chan T) T {
	t.Helper()
	select {
	case event := <-events:
		return event
	case <-time.After(5 * time.Second):
		t.Fatal("the expected event did not arrive within 5s")
	}
	var zero T
	return zero
}
