//go:build !windows

package daemonsocket

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os"

	"github.com/Herrscherd/herrscher/core/internal/sockfile"
)

const ownerOnlyMode = 0o600

func listen(ctx context.Context, path string) (net.Listener, error) {
	return sockfile.Listen(ctx, path, ownerOnlyMode)
}

// RemoveFiles removes the socket files at paths. It leaves alone a path that holds nothing, or something that is not a
// socket.
func RemoveFiles(paths ...string) error {
	var errs []error
	for _, path := range paths {
		if err := removeFile(path); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func removeFile(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode().Type() != fs.ModeSocket {
		return nil
	}
	return os.Remove(path)
}
