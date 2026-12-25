//go:build !windows

package daemonproxy

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/daemontest"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
)

const (
	testTimeout  = 5 * time.Second
	testInstance = "proxy-test"
)

func TestProxyCommandCarriesOneRequestAndItsAnswer(t *testing.T) {
	layout := runtimetest.Layout(t)
	daemontest.Handle(t, daemonlink.CommandPath(layout, testInstance), func(conn net.Conn) {
		line, err := bufio.NewReader(conn).ReadBytes('\n')
		if err != nil {
			return
		}
		if !strings.Contains(string(line), `"argv":["session","list"]`) {
			return
		}
		answer := `{"ok":"listed"}` + "\n"
		_, writeErr := io.WriteString(conn, answer)
		obs.LogCleanup(writeErr)
	})
	request := `{"argv":["session","list"],"lang":"en"}` + "\n"
	var answer strings.Builder
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	defer cancel()
	if err := Run(ctx, layout, testInstance, Command, strings.NewReader(request), &answer); err != nil {
		t.Fatal(err)
	}
	if answer.String() != `{"ok":"listed"}`+"\n" {
		t.Fatalf("answer = %q", answer.String())
	}
}

func TestProxyEventsStreamUntilTheDaemonCloses(t *testing.T) {
	layout := runtimetest.Layout(t)
	daemontest.Handle(t, daemonlink.EventsPath(layout, testInstance), streamEventsAfterCursor)
	stdin, stdinWriter := io.Pipe()
	t.Cleanup(func() { obs.LogCleanup(stdinWriter.Close()) })
	stdout, stdoutWriter := io.Pipe()
	t.Cleanup(func() { obs.LogCleanup(stdoutWriter.Close()) })
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, layout, testInstance, Events, stdin, stdoutWriter)
	}()
	if _, err := io.WriteString(stdinWriter, `{"session":"a"}`+"\n"); err != nil {
		t.Fatal(err)
	}
	expectLines(t, bufio.NewReader(stdout), `{"session":"a","seq":1}`, `{"session":"a","seq":2}`)
	if err := stdinWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Run returned %v after the client closed its side, want nil", err)
	}
}

func streamEventsAfterCursor(conn net.Conn) {
	reader := bufio.NewReader(conn)
	cursor, err := reader.ReadBytes('\n')
	if err != nil || !strings.Contains(string(cursor), `"session"`) {
		return
	}
	for _, line := range []string{`{"session":"a","seq":1}`, `{"session":"a","seq":2}`} {
		if _, writeErr := io.WriteString(conn, line+"\n"); writeErr != nil {
			return
		}
	}
	_, drainErr := io.Copy(io.Discard, reader)
	obs.LogCleanup(drainErr)
}

func expectLines(t *testing.T, lines *bufio.Reader, want ...string) {
	t.Helper()
	for _, expected := range want {
		got, err := lines.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if got != expected+"\n" {
			t.Fatalf("line = %q, want %q", got, expected)
		}
	}
}

func TestProxyReportsADaemonThatIsNotRunning(t *testing.T) {
	layout := runtimetest.Layout(t)
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	defer cancel()
	for _, channel := range []Channel{Command, Events} {
		err := Run(ctx, layout, testInstance, channel, strings.NewReader(""), io.Discard)
		if !errors.Is(err, errDaemonAbsent) {
			t.Fatalf("%s: Run error = %v, want errDaemonAbsent", channel, err)
		}
	}
}

func TestProxyReturnsCleanlyWhenTheDaemonHangsUp(t *testing.T) {
	layout := runtimetest.Layout(t)
	daemontest.Handle(t, daemonlink.EventsPath(layout, testInstance), func(net.Conn) {})
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	defer cancel()
	if err := Run(ctx, layout, testInstance, Events, strings.NewReader(""), io.Discard); err != nil {
		t.Fatalf("Run error = %v, want nil when the daemon closes", err)
	}
}

func TestProxyStopsWhenItsContextEnds(t *testing.T) {
	layout := runtimetest.Layout(t)
	daemontest.Handle(t, daemonlink.EventsPath(layout, testInstance), func(conn net.Conn) {
		_, drainErr := io.Copy(io.Discard, conn)
		obs.LogCleanup(drainErr)
	})
	stdin, stdinWriter := io.Pipe()
	t.Cleanup(func() { obs.LogCleanup(stdinWriter.Close()) })
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, layout, testInstance, Events, stdin, io.Discard)
	}()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run error = %v, want context.Canceled", err)
		}
	case <-time.After(testTimeout):
		t.Fatal("Run did not return after its context ended")
	}
}

func TestProxyRelaysTheWholeRequestWhenStdinEndsFirst(t *testing.T) {
	layout := runtimetest.Layout(t)
	const request = `{"session":"a","seq":0}` + "\n"
	received := make(chan string, 1)
	daemontest.Handle(t, daemonlink.EventsPath(layout, testInstance), func(conn net.Conn) {
		body, err := io.ReadAll(conn)
		if err != nil {
			return
		}
		received <- string(body)
		_, writeErr := io.WriteString(conn, `{"session":"a","seq":1}`+"\n")
		obs.LogCleanup(writeErr)
	})
	stdin, stdinWriter := io.Pipe()
	t.Cleanup(func() { obs.LogCleanup(stdinWriter.Close()) })
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, layout, testInstance, Events, stdin, io.Discard)
	}()
	first, second := request[:len(request)/2], request[len(request)/2:]
	if _, err := io.WriteString(stdinWriter, first); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(stdinWriter, second); err != nil {
		t.Fatal(err)
	}
	if err := stdinWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Run error = %v, want nil once the daemon answered", err)
	}
	if got := <-received; got != request {
		t.Fatalf("daemon received %q, want the whole request %q followed by end of input", got, request)
	}
}

func TestProxyReportsAnUnsafeRuntimeDirAsItsOwnError(t *testing.T) {
	layout := runtimetest.Layout(t)
	if err := os.Chmod(layout.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	defer cancel()
	err := Run(ctx, layout, testInstance, Command, strings.NewReader(""), io.Discard)
	if _, ok := errors.AsType[*runtimedir.UnsafeError](err); !ok {
		t.Fatalf("Run error = %v, want the unsafe runtime directory", err)
	}
	if errors.Is(err, errDaemonAbsent) {
		t.Fatal("an unsafe runtime directory must not read as a daemon that is not running")
	}
}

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
