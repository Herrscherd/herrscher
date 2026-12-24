package deadline_test

import (
	"context"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/deadline"
)

func TestWithinReportsWhetherTheRunReturnedInTime(t *testing.T) {
	if !deadline.Within(t.Context(), func() {}) {
		t.Fatal("a run that returns at once is reported as late")
	}
	release := make(chan struct{})
	defer close(release)
	bounded, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()
	if deadline.Within(bounded, func() { <-release }) {
		t.Fatal("a run that never returns is reported as in time")
	}
}
