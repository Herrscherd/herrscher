package host

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

const serverJoinBudget = 30 * time.Second

func openTestCommandSocket(ctx context.Context, t *testing.T, layout runtimedir.Layout, path string) net.Listener {
	t.Helper()
	listener, err := openSocket(ctx, clitext.NewMessages(), layout, path)
	if err != nil {
		t.Fatalf("open command socket: %v", err)
	}
	return listener
}

func serveTestCommandSocket(ctx context.Context, t *testing.T, layout runtimedir.Layout, path string, disp dispatcher, readTimeout time.Duration) {
	t.Helper()
	ctx, cancel := context.WithCancel(ctx)
	served := acceptCommands(ctx, openTestCommandSocket(ctx, t, layout, path), disp, readTimeout, serverJoinBudget, func(budget time.Duration) {
		t.Errorf("command handler overran its join budget of %v", budget)
	})
	t.Cleanup(func() {
		cancel()
		select {
		case <-served.released:
		case <-time.After(2 * serverJoinBudget):
			t.Fatal("command socket was never released")
		}
	})
}
