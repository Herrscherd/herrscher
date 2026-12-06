package host

import (
	"context"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

const serverJoinBudget = 30 * time.Second

func serveTestCommandSocket(ctx context.Context, t *testing.T, layout runtimedir.Layout, path string, disp dispatcher, readTimeout time.Duration) commandAcceptor {
	t.Helper()
	listener, err := openSocket(ctx, newHostMessages(), layout, path)
	if err != nil {
		t.Fatalf("open command socket: %v", err)
	}
	return acceptCommands(ctx, listener, disp, readTimeout, serverJoinBudget, func(time.Duration) {})
}
