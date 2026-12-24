//go:build !windows

package host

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
	if err := closeWriteSide(client); !errors.Is(err, errProxyNoHalfClose) {
		t.Fatalf("closeWriteSide error = %v, want errProxyNoHalfClose", err)
	}
}

func TestProxyReportsASocketItCannotOpenWithItsCause(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root opens every socket, so no permission can refuse this dial")
	}
	layout := testRuntime(t)
	path := CommandSocketPathIn(layout, proxyTestInstance)
	serveProxyDaemon(t, path, func(net.Conn) {})
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), proxyTestTimeout)
	defer cancel()
	err := RunProxy(ctx, clitext.NewMessages(), layout, "", proxyTestInstance, ProxyCommand, strings.NewReader(""), io.Discard)
	if !errors.Is(err, errProxyDialFailed) {
		t.Fatalf("RunProxy error = %v, want errProxyDialFailed", err)
	}
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("RunProxy error = %v, want the permission cause kept", err)
	}
	if errors.Is(err, errProxyDaemonAbsent) {
		t.Fatal("a socket this user may not open must not read as a daemon that is not running")
	}
}

func TestProxyDialTimeoutOnAnAbsentSocketReportsNoDaemon(t *testing.T) {
	err := proxyDialError(t.Context(), os.ErrDeadlineExceeded, testSocketPath(t, "absent.sock"))
	if !errors.Is(err, errProxyDaemonAbsent) {
		t.Fatalf("proxyDialError = %v, want errProxyDaemonAbsent for a socket that does not exist", err)
	}
}

func TestProxyWithoutAnInstanceIDReportsNoDaemonWithoutDialingTheNamelessSocket(t *testing.T) {
	layout := testRuntime(t)
	dialed := make(chan struct{}, 1)
	serveProxyDaemon(t, layout.Socket("herrscher-command-"), func(net.Conn) { dialed <- struct{}{} })
	serveProxyDaemon(t, layout.Socket("herrscher-events-"), func(net.Conn) { dialed <- struct{}{} })
	ctx, cancel := context.WithTimeout(context.Background(), proxyTestTimeout)
	defer cancel()
	for _, channel := range []ProxyChannel{ProxyCommand, ProxyEvents} {
		err := RunProxy(ctx, clitext.NewMessages(), layout, filepath.Join(t.TempDir(), "absent.json"), "", channel, strings.NewReader(""), io.Discard)
		if !errors.Is(err, errProxyDaemonAbsent) {
			t.Fatalf("%s: RunProxy without an id = %v, want errProxyDaemonAbsent", channel, err)
		}
	}
	select {
	case <-dialed:
		t.Fatal("a proxy without an instance id dialed the socket of an empty id")
	default:
	}
}
