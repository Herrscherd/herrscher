//go:build !windows

package daemonlink

import (
	"context"
	"net"

	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

func socketPath(layout runtimedir.Layout, name string) string {
	return layout.Socket(name)
}

func connect(ctx context.Context, path string) (net.Conn, error) {
	return new(net.Dialer).DialContext(ctx, "unix", path)
}
