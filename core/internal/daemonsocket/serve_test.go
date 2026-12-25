//go:build !windows

package daemonsocket_test

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/daemonsocket"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/daemontest"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
)

const patience = 5 * time.Second

func served(t *testing.T, commands daemonsocket.Dispatcher) (runtimedir.Layout, string) {
	t.Helper()
	layout := runtimetest.Layout(t)
	path := layout.Socket("cmd")
	daemontest.Serve(t, layout, path, commands)
	return layout, path
}

func ended(t *testing.T, done <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(patience):
		t.Fatalf("%s never happened", what)
	}
}

func dialed(t *testing.T, layout runtimedir.Layout, path string) net.Conn {
	t.Helper()
	conn, err := daemonlink.Dial(t.Context(), layout, path)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	return conn
}

func TestACommandIsAnsweredWithItsOutput(t *testing.T) {
	commands := &daemontest.Recorder{Out: `[{"name":"lead1"}]`}
	layout, path := served(t, commands)
	resp := daemontest.Send(t, layout, path, protocol.CommandRequest{Argv: []string{"session", "list", "--json"}})
	if resp.Protocol != protocol.Version || resp.Ok == nil || *resp.Ok != commands.Out || resp.Err != nil {
		t.Fatalf("response = %+v, want the output %q", resp, commands.Out)
	}
	if len(commands.Argv) != 3 || commands.Argv[0] != "session" {
		t.Fatalf("argv not forwarded: %v", commands.Argv)
	}
}

func TestACommandThatFailsIsAnsweredWithItsError(t *testing.T) {
	layout, path := served(t, &daemontest.Recorder{Err: errors.New("boom")})
	resp := daemontest.Send(t, layout, path, protocol.CommandRequest{Argv: []string{"session", "list"}})
	if resp.Ok != nil || resp.Err == nil || *resp.Err != "boom" || resp.Code != protocol.ErrorCommandFailed {
		t.Fatalf("response = %+v, want the error boom", resp)
	}
}

func TestAMalformedRequestRunsNothing(t *testing.T) {
	for name, line := range map[string]string{"not json": "not json", "empty line": "", "no argv": `{"argv":[]}`} {
		t.Run(name, func(t *testing.T) {
			commands := &daemontest.Recorder{Out: "unused"}
			layout, path := served(t, commands)
			resp := daemontest.SendLine(t, layout, path, line)
			if resp.Protocol != protocol.Version || resp.Err == nil || resp.Code != protocol.ErrorMalformedRequest {
				t.Fatalf("response = %+v, want the code %q", resp, protocol.ErrorMalformedRequest)
			}
			if commands.Argv != nil {
				t.Fatalf("a malformed request ran %v", commands.Argv)
			}
		})
	}
}

func TestACommandRunsInTheLanguageOfItsCaller(t *testing.T) {
	var seen i18n.Language
	layout, path := served(t, daemontest.DispatcherFunc(func(ctx context.Context, _ []string) (string, error) {
		seen = clitext.CallerLanguage(ctx, func() i18n.Language { return i18n.English })
		return "", nil
	}))
	for named, want := range map[string]i18n.Language{"fr": i18n.French, "": i18n.English} {
		daemontest.Send(t, layout, path, protocol.CommandRequest{Argv: []string{"session", "scrollback"}, Lang: named})
		if seen != want {
			t.Errorf("a request in %q ran in %v, want %v", named, seen, want)
		}
	}
}

func TestACommandRunsWithTheTokenOfItsCaller(t *testing.T) {
	var seen string
	layout, path := served(t, daemontest.DispatcherFunc(func(ctx context.Context, _ []string) (string, error) {
		seen = authz.CallerToken(ctx)
		return "", nil
	}))
	daemontest.Send(t, layout, path, protocol.CommandRequest{Argv: []string{"approve", "ask"}, Token: "tok-s1"})
	if seen != "tok-s1" {
		t.Fatalf("the command ran with the token %q, want the one the request carried", seen)
	}
}

func opened(t *testing.T, server *daemonsocket.Server) (runtimedir.Layout, string, daemonsocket.Serving, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	layout := runtimetest.Layout(t)
	path := layout.Socket("cmd")
	listener, err := daemonsocket.Listen(ctx, layout, path)
	if err != nil {
		t.Fatal(err)
	}
	return layout, path, server.Serve(ctx, listener), cancel
}

func TestASilentConnectionIsAnsweredThenClosed(t *testing.T) {
	layout, path, _, _ := opened(t, &daemonsocket.Server{Commands: &daemontest.Recorder{}, ReadTimeout: 50 * time.Millisecond, JoinBudget: patience, OnOverrun: func(time.Duration) {}})
	conn := dialed(t, layout, path)
	if err := conn.SetReadDeadline(time.Now().Add(patience)); err != nil {
		t.Fatal(err)
	}
	answer, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("the connection stayed open after %q: %v", answer, err)
	}
	if len(answer) == 0 {
		t.Fatal("the silent connection was closed without an answer")
	}
}

func TestAStuckCommandHoldsTheReleaseNoLongerThanTheJoinBudget(t *testing.T) {
	stuck, entered := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(stuck) })
	overruns := make(chan time.Duration, 2)
	const budget = 200 * time.Millisecond
	layout, path, serving, stop := opened(t, &daemonsocket.Server{
		Commands: daemontest.DispatcherFunc(func(context.Context, []string) (string, error) {
			close(entered)
			<-stuck
			return "late", nil
		}),
		JoinBudget: budget,
		OnOverrun:  func(budget time.Duration) { overruns <- budget },
	})
	conn := dialed(t, layout, path)
	if _, err := conn.Write([]byte(`{"argv":["stuck"]}` + "\n")); err != nil {
		t.Fatal(err)
	}
	ended(t, entered, "the start of the command")
	stop()
	ended(t, serving.Released, "the release with a stuck command")
	if len(overruns) != 1 || <-overruns != budget {
		t.Fatal("the stuck command was not announced exactly once with its budget")
	}
	if _, err := daemonlink.Dial(t.Context(), layout, path); !daemonlink.IsNotRunning(err) {
		t.Fatalf("Dial after the release = %v, want no daemon", err)
	}
}

func TestAnIdleConnectionIsClosedOnceTheJoinBudgetIsSpent(t *testing.T) {
	layout, path, serving, stop := opened(t, &daemonsocket.Server{Commands: &daemontest.Recorder{}, JoinBudget: 200 * time.Millisecond, OnOverrun: func(time.Duration) {}})
	conn := dialed(t, layout, path)
	stop()
	ended(t, serving.Released, "the release with an idle connection")
	if err := conn.SetReadDeadline(time.Now().Add(patience)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Read(make([]byte, 1)); errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
		t.Fatal("the idle connection stayed open after the release")
	}
}

func isTimeout(err error) bool {
	failure, ok := errors.AsType[net.Error](err)
	return ok && failure.Timeout()
}

func TestACleanReleaseAnnouncesNoOverrun(t *testing.T) {
	overruns := make(chan time.Duration, 1)
	_, _, serving, stop := opened(t, &daemonsocket.Server{Commands: &daemontest.Recorder{}, JoinBudget: patience, OnOverrun: func(budget time.Duration) { overruns <- budget }})
	stop()
	ended(t, serving.Released, "the release without a connection")
	if len(overruns) != 0 {
		t.Fatal("a clean release announced an overrun")
	}
}

type gatedListener struct {
	closing chan struct{}
	gate    chan struct{}
}

func (l *gatedListener) Accept() (net.Conn, error) {
	<-l.gate
	return nil, net.ErrClosed
}

func (l *gatedListener) Close() error {
	close(l.closing)
	<-l.gate
	return nil
}

func (l *gatedListener) Addr() net.Addr { return nil }

func TestServingStopsOnlyOnceItsListenerIsReallyClosed(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	listener := &gatedListener{closing: make(chan struct{}), gate: make(chan struct{})}
	server := &daemonsocket.Server{Commands: &daemontest.Recorder{}, JoinBudget: patience, OnOverrun: func(time.Duration) {}}
	serving := server.Serve(ctx, listener)
	stop()
	ended(t, listener.closing, "the close of the listener")
	select {
	case <-serving.Stopped:
		t.Fatal("the socket reported stopped while its listener was still closing")
	default:
	}
	close(listener.gate)
	ended(t, serving.Stopped, "the stop after the listener closed")
}
