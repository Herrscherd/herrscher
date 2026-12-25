// Package daemontest stands in for a daemon behind its local sockets.
package daemontest

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/daemonsocket"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

const joinBudget = 30 * time.Second

// DispatcherFunc answers a command with a function.
type DispatcherFunc func(ctx context.Context, argv []string) (string, error)

// Dispatch calls f.
func (f DispatcherFunc) Dispatch(ctx context.Context, argv []string) (string, error) {
	return f(ctx, argv)
}

// Recorder answers every command with Out and Err, and keeps the last argv it received.
type Recorder struct {
	Out  string
	Err  error
	Argv []string
}

// Dispatch records argv and returns the prepared answer.
func (r *Recorder) Dispatch(_ context.Context, argv []string) (string, error) {
	r.Argv = argv
	return r.Out, r.Err
}

// Serve answers the commands that arrive at path until the test ends, and fails the test when one is still running then.
func Serve(tb testing.TB, layout runtimedir.Layout, path string, commands daemonsocket.Dispatcher) {
	tb.Helper()
	ServeWith(tb, layout, path, daemonsocket.Server{Commands: commands})
}

// ServeWith is Serve for a server with its own settings. It sets the join budget itself.
func ServeWith(tb testing.TB, layout runtimedir.Layout, path string, server daemonsocket.Server) {
	tb.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	listener, err := daemonsocket.Listen(ctx, layout, path)
	if err != nil {
		cancel()
		tb.Fatalf("open the command socket: %v", err)
	}
	server.JoinBudget = joinBudget
	server.OnOverrun = func(budget time.Duration) {
		tb.Errorf("a command was still running %v after the end of the test", budget)
	}
	serving := server.Serve(ctx, listener)
	tb.Cleanup(func() {
		cancel()
		<-serving.Released
	})
}

// Handle gives every connection to path to handle, then closes it, until the test ends.
func Handle(tb testing.TB, path string, handle func(net.Conn)) {
	tb.Helper()
	listener, err := (&net.ListenConfig{}).Listen(tb.Context(), "unix", path)
	if err != nil {
		tb.Fatalf("listen at %q: %v", path, err)
	}
	tb.Cleanup(func() { obs.LogCleanup(listener.Close()) })
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				defer obs.CloseRead(conn)
				handle(conn)
			}()
		}
	}()
}

// Dead leaves at path the socket file of a daemon that is gone.
func Dead(tb testing.TB, path string) {
	tb.Helper()
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		tb.Fatalf("listen at %q: %v", path, err)
	}
	listener.SetUnlinkOnClose(false)
	if err := listener.Close(); err != nil {
		tb.Fatal(err)
	}
	if _, err := os.Lstat(path); err != nil {
		tb.Fatalf("the dead socket file is not there: %v", err)
	}
}

// Send writes req at path as it is and returns the raw response.
func Send(tb testing.TB, layout runtimedir.Layout, path string, req protocol.CommandRequest) protocol.CommandResponse {
	tb.Helper()
	line, err := json.Marshal(req)
	if err != nil {
		tb.Fatal(err)
	}
	return SendLine(tb, layout, path, string(line))
}

// SendLine writes line at path and returns the response.
func SendLine(tb testing.TB, layout runtimedir.Layout, path, line string) protocol.CommandResponse {
	tb.Helper()
	conn, err := daemonlink.Dial(tb.Context(), layout, path)
	if err != nil {
		tb.Fatalf("dial: %v", err)
	}
	defer obs.CloseRead(conn)
	if _, writeErr := conn.Write([]byte(line + "\n")); writeErr != nil {
		tb.Fatalf("write: %v", writeErr)
	}
	answer, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		tb.Fatalf("read: %v", err)
	}
	var resp protocol.CommandResponse
	if err := json.Unmarshal(answer, &resp); err != nil {
		tb.Fatalf("decode %q: %v", answer, err)
	}
	return resp
}
