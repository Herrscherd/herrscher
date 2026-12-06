package host

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

const serverJoinBudget = 30 * time.Second

func openTestCommandSocket(ctx context.Context, t *testing.T, layout runtimedir.Layout, path string) net.Listener {
	t.Helper()
	listener, err := openSocket(ctx, newHostMessages(), layout, path)
	if err != nil {
		t.Fatalf("open command socket: %v", err)
	}
	return listener
}

func serveTestCommandSocket(ctx context.Context, t *testing.T, layout runtimedir.Layout, path string, disp dispatcher, readTimeout time.Duration) {
	t.Helper()
	acceptCommands(ctx, openTestCommandSocket(ctx, t, layout, path), disp, readTimeout, serverJoinBudget, func(time.Duration) {})
}
