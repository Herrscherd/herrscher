//go:build !windows

package daemonproxy

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func TestCloseWriteSideRefusesAConnectionThatCannotEndItsWrites(t *testing.T) {
	client, server := net.Pipe()
	t.Cleanup(func() {
		obs.LogCleanup(client.Close())
		obs.LogCleanup(server.Close())
	})
	if err := closeWriteSide(client); !errors.Is(err, errNoHalfClose) {
		t.Fatalf("closeWriteSide error = %v, want errNoHalfClose", err)
	}
}

func TestProxyReportsASocketItCannotOpenWithItsCause(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root opens every socket, so no permission can refuse this dial")
	}
	layout := runtimetest.Layout(t)
	path := daemonlink.CommandPath(layout, testInstance)
	daemontest.Handle(t, path, func(net.Conn) {})
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	defer cancel()
	err := Run(ctx, layout, testInstance, Command, strings.NewReader(""), io.Discard)
	if !errors.Is(err, errDialFailed) {
		t.Fatalf("Run error = %v, want errDialFailed", err)
	}
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("Run error = %v, want the permission cause kept", err)
	}
	if errors.Is(err, errDaemonAbsent) {
		t.Fatal("a socket this user may not open must not read as a daemon that is not running")
	}
}

func TestADialThatFoundNoDaemonReportsItAbsent(t *testing.T) {
	err := dialFailure(&daemonlink.NotRunningError{})
	if !errors.Is(err, errDaemonAbsent) {
		t.Fatalf("dialFailure = %v, want errDaemonAbsent for a daemon that is not running", err)
	}
}

func TestProxyWithoutAnInstanceIDReportsNoDaemonWithoutDialingTheNamelessSocket(t *testing.T) {
	layout := runtimetest.Layout(t)
	dialed := make(chan struct{}, 1)
	daemontest.Handle(t, layout.Socket("herrscher-command-"), func(net.Conn) { dialed <- struct{}{} })
	daemontest.Handle(t, layout.Socket("herrscher-events-"), func(net.Conn) { dialed <- struct{}{} })
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	defer cancel()
	for _, channel := range []Channel{Command, Events} {
		err := Run(ctx, layout, "", channel, strings.NewReader(""), io.Discard)
		if !errors.Is(err, errDaemonAbsent) {
			t.Fatalf("%s: Run without an id = %v, want errDaemonAbsent", channel, err)
		}
	}
	select {
	case <-dialed:
		t.Fatal("a proxy without an instance id dialed the socket of an empty id")
	default:
	}
}
