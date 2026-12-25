//go:build !windows

package daemonproxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/openconn"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errDaemonAbsent = localized.NewSentinel(clitext.HostFaultProxyDaemonAbsent, "the herrscher daemon does not answer on this machine: start it with herrscher serve")
	errDialFailed   = localized.NewSentinel(clitext.HostFaultProxyDialFailed, "the herrscher daemon socket cannot be opened")
	errNoHalfClose  = localized.NewSentinel(clitext.HostFaultProxyNoHalfClose, "the socket cannot end its write side")
)

// Run relays stdin and stdout to the socket of channel of the daemon serving instanceID, and fails with a daemon-absent
// error when nothing listens. It returns once the daemon closes its side or ctx ends, without waiting for stdin to end.
func Run(ctx context.Context, layout runtimedir.Layout, instanceID string, channel Channel, stdin io.Reader, stdout io.Writer) error {
	path, err := channel.socket(layout, instanceID)
	if err != nil {
		return err
	}
	conn, err := daemonlink.Dial(ctx, layout, path)
	if err != nil {
		return dialFailure(err)
	}
	return relay(ctx, conn, stdin, stdout)
}

func (c Channel) socket(layout runtimedir.Layout, instanceID string) (string, error) {
	switch c {
	case Command:
		return daemonlink.CommandPath(layout, instanceID), nil
	case Events:
		return daemonlink.EventsPath(layout, instanceID), nil
	}
	return "", errUnknownChannel
}

func dialFailure(err error) error {
	if daemonlink.IsNotRunning(err) {
		return errDaemonAbsent
	}
	if dropped, ok := errors.AsType[*daemonlink.DialError](err); ok {
		return fmt.Errorf("%w: %w", errDialFailed, dropped.Cause)
	}
	return err
}

func relay(ctx context.Context, conn net.Conn, stdin io.Reader, stdout io.Writer) error {
	stop := openconn.CloseOnDone(ctx, conn)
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
	obs.LogCleanup(ignoreVoluntaryClose(err))
	obs.LogCleanup(ignoreVoluntaryClose(closeWriteSide(conn)))
}

func endRequests(stdin io.Reader, conn net.Conn) {
	if closer, ok := stdin.(io.Closer); ok {
		obs.LogCleanup(closer.Close())
	}
	obs.CloseRead(conn)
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
		return errNoHalfClose
	}
	return half.CloseWrite()
}
