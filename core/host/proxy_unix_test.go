//go:build !windows

package host

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"strings"
	"testing"
)

func TestCloseWriteSideRefusesAConnectionThatCannotEndItsWrites(t *testing.T) {
	client, server := net.Pipe()
	t.Cleanup(func() {
		logCleanup(client.Close())
		logCleanup(server.Close())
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
	path := CommandSocketPathIn(layout, "")
	serveProxyDaemon(t, path, func(net.Conn) {})
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), proxyTestTimeout)
	defer cancel()
	err := RunProxy(ctx, layout, "", "", ProxyCommand, strings.NewReader(""), io.Discard)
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
