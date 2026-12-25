//go:build unix

package daemonproxy

import (
	"context"
	"io"
	"net"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/daemontest"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
)

func TestProxyReturnsWhenTheDaemonClosesWhileStdinBlocks(t *testing.T) {
	layout := runtimetest.Layout(t)
	daemontest.Handle(t, daemonlink.EventsPath(layout, testInstance), func(conn net.Conn) {
		_, writeErr := io.WriteString(conn, `{"session":"a","seq":1}`+"\n")
		obs.LogCleanup(writeErr)
	})
	stdin := blockingStdin(t)
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, layout, testInstance, Events, stdin, io.Discard)
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run error = %v, want nil when the daemon closes", err)
		}
	case <-time.After(testTimeout):
		t.Fatal("Run waits on a blocking stdin after the daemon closed its side")
	}
}

func blockingStdin(t *testing.T) *os.File {
	t.Helper()
	var fds [2]int
	if err := syscall.Pipe(fds[:]); err != nil {
		t.Fatal(err)
	}
	reader := os.NewFile(uintptr(fds[0]), "proxy-stdin")
	writer := os.NewFile(uintptr(fds[1]), "proxy-stdin-writer")
	t.Cleanup(func() {
		obs.LogCleanup(writer.Close())
		obs.LogCleanup(reader.Close())
	})
	return reader
}
