//go:build !windows

package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"syscall"
)

// RunProxy relays stdin and stdout to the daemon socket of channel on this
// machine. The daemon is the one serving statePath, found by the instance id that
// state stores, or optID when it stores none; with neither there is no daemon to
// reach. When stdin ends before the daemon closes, every byte read from it is
// sent and the daemon then sees end of input. The call returns once the daemon
// closes its side, or with the context error when ctx ends first; it does not
// wait for stdin to end. A read of stdin still blocked at that point keeps its
// goroutine alive until the read returns: the bytes it read are then written to
// the closed socket, which fails, or the read reports end of input. A read that
// never returns keeps the goroutine until the process exits, and input not yet
// read by then is not sent. When stdin implements io.Closer, the call closes it,
// which ends a read that the file can interrupt. It fails with a daemon-absent
// error when nothing listens.
func RunProxy(ctx context.Context, layout RuntimeLayout, statePath, optID string, channel ProxyChannel, stdin io.Reader, stdout io.Writer) error {
	instanceID, err := ServedInstanceID(statePath, optID)
	if err != nil {
		return err
	}
	path, err := proxySocketPath(layout, instanceID, channel)
	if err != nil {
		return err
	}
	if instanceID == "" {
		return errProxyDaemonAbsent
	}
	conn, err := dialProxySocket(ctx, layout, path)
	if err != nil {
		return err
	}
	return relayProxy(ctx, conn, stdin, stdout)
}

func dialProxySocket(ctx context.Context, layout RuntimeLayout, path string) (net.Conn, error) {
	if err := ensureRuntimeDir(newHostMessages(), layout, path); err != nil {
		return nil, err
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		return nil, proxyDialError(ctx, err)
	}
	return conn, nil
}

func proxyDialError(ctx context.Context, dialErr error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if socketAbsent(dialErr) {
		return errProxyDaemonAbsent
	}
	return fmt.Errorf("%w: %w", errProxyDialFailed, dialErr)
}

func proxySocketPath(layout RuntimeLayout, instanceID string, channel ProxyChannel) (string, error) {
	switch channel {
	case ProxyCommand:
		return CommandSocketPathIn(layout, instanceID), nil
	case ProxyEvents:
		return EventsSocketPathIn(layout, instanceID), nil
	}
	return "", errUnknownProxyChannel
}

func relayProxy(ctx context.Context, conn net.Conn, stdin io.Reader, stdout io.Writer) error {
	stop := closeOnDone(ctx, conn)
	defer stop()
	go relayRequests(conn, stdin)
	_, err := io.Copy(stdout, conn)
	endRequests(stdin, conn)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return err
}

func relayRequests(conn net.Conn, stdin io.Reader) {
	_, err := io.Copy(conn, stdin)
	logCleanup(ignoreVoluntaryClose(err))
	logCleanup(ignoreVoluntaryClose(closeWriteSide(conn)))
}

func endRequests(stdin io.Reader, conn net.Conn) {
	if closer, ok := stdin.(io.Closer); ok {
		logCleanup(closer.Close())
	}
	closeRead(conn)
}

func ignoreVoluntaryClose(err error) error {
	if errors.Is(err, os.ErrClosed) || errors.Is(err, net.ErrClosed) || errors.Is(err, io.ErrClosedPipe) {
		return nil
	}
	return err
}

type writeHalfCloser interface {
	CloseWrite() error
}

func closeWriteSide(conn net.Conn) error {
	half, ok := conn.(writeHalfCloser)
	if !ok {
		return errProxyNoHalfClose
	}
	return half.CloseWrite()
}

func socketAbsent(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED)
}
