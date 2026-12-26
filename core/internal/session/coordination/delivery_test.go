package coordination

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
)

func TestSeedWithRetryHonoursCtxCancel(t *testing.T) {
	var attempts int
	seedFunc := func(_, _ string, _ backlog.Handoff) bool { attempts++; return false }
	c := newCoordinator(&fakeCreator{}, fakeAgents{}, &fakeWorktrees{}, fakeSessions{}, &fakeCloser{}, seedFunc)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if ok := c.deliver(ctx, "b", "task", backlog.Handoff{}); ok {
		t.Fatal("expected seedWithRetry to fail with a cancelled ctx")
	}
	if attempts != 1 {
		t.Fatalf("expected exactly 1 seed attempt with pre-cancelled ctx, got %d", attempts)
	}
}
