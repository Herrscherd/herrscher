//go:build windows

package daemonlink

import (
	"context"
	"net"

	"github.com/Microsoft/go-winio"

	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

const pipePrefix = `\\.\pipe\`

func socketPath(_ runtimedir.Layout, name string) string {
	return pipePrefix + name
}

func connect(ctx context.Context, path string) (net.Conn, error) {
	return winio.DialPipeContext(ctx, path)
}
