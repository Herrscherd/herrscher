package daemonlink

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

const dialTimeout = 500 * time.Millisecond

// Dial opens the daemon socket at path. It fails with the end of ctx, with the refusal of an unsafe runtime directory,
// with a NotRunningError when nothing listens there, and with a DialError when something is there but cannot be opened.
func Dial(ctx context.Context, layout runtimedir.Layout, path string) (net.Conn, error) {
	if path == "" {
		return nil, &NotRunningError{}
	}
	if err := layout.Check(path); err != nil {
		return nil, err
	}
	dialCtx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	conn, err := connect(dialCtx, path)
	if err != nil {
		return nil, dialError(ctx, err, path)
	}
	return conn, nil
}

func dialError(ctx context.Context, cause error, path string) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if refusesAsAbsent(cause) || missing(path) {
		return &NotRunningError{Socket: path}
	}
	return &DialError{Path: path, Cause: cause}
}

func refusesAsAbsent(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED)
}

func missing(path string) bool {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	_, err = root.Lstat(filepath.Base(path))
	return errors.Is(errors.Join(err, root.Close()), fs.ErrNotExist)
}
