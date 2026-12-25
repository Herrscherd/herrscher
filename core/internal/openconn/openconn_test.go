package openconn_test

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/openconn"
)

func isClosed(t *testing.T, conn net.Conn) bool {
	t.Helper()
	err := conn.SetDeadline(time.Now().Add(time.Minute))
	return errors.Is(err, io.ErrClosedPipe)
}

func pipeEnd(t *testing.T) net.Conn {
	t.Helper()
	near, far := net.Pipe()
	t.Cleanup(func() {
		obs.CloseRead(near)
		obs.CloseRead(far)
	})
	return near
}

func TestCloseAllClosesOnlyTheConnectionsStillServed(t *testing.T) {
	served, finished := pipeEnd(t), pipeEnd(t)
	conns := openconn.NewSet()
	conns.Add(served)
	conns.Add(finished)
	conns.Remove(finished)

	conns.CloseAll()

	if !isClosed(t, served) {
		t.Error("a connection still served must be closed")
	}
	if isClosed(t, finished) {
		t.Error("a connection taken out of the set must be left alone")
	}
}

func TestCloseOnDoneClosesTheConnectionBeforeItsReleaseReturns(t *testing.T) {
	conn := pipeEnd(t)
	ctx, cancel := context.WithCancel(t.Context())
	release := openconn.CloseOnDone(ctx, conn)

	cancel()
	release()

	if !isClosed(t, conn) {
		t.Error("the connection must be closed once the context has ended")
	}
}

func TestCloseOnDoneLeavesAReleasedConnectionOpen(t *testing.T) {
	conn := pipeEnd(t)
	ctx, cancel := context.WithCancel(t.Context())
	release := openconn.CloseOnDone(ctx, conn)

	release()
	cancel()

	if isClosed(t, conn) {
		t.Error("a released connection must outlive the context")
	}
}
