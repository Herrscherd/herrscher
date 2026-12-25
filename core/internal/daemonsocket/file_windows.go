//go:build windows

package daemonsocket

import (
	"context"
	"net"

	"github.com/Microsoft/go-winio"
)

const ownerOnlyDescriptor = "D:P(A;;GA;;;OW)"

func listen(_ context.Context, path string) (net.Listener, error) {
	return winio.ListenPipe(path, &winio.PipeConfig{SecurityDescriptor: ownerOnlyDescriptor})
}

// RemoveFiles does nothing on Windows, where a pipe leaves no file behind.
func RemoveFiles(_ ...string) error {
	return nil
}
