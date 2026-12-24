package host

import (
	"context"
	"errors"
	"net"
	"runtime"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func TestCommandSocketReleasesWithinItsJoinBudgetWhenAHandlerNeverEnds(t *testing.T) {
	path := testSocketPath(t, "cmd.sock")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stuck := make(chan struct{})
	t.Cleanup(func() { close(stuck) })
	entered := make(chan struct{})
	disp := dispatcherFunc(func(context.Context, []string) (string, error) {
		close(entered)
		<-stuck
		return "late", nil
	})
	listener, err := openSocket(ctx, clitext.NewMessages(), isolatedRuntimeDir(t), path)
	if err != nil {
		t.Fatal(err)
	}
	var overruns atomic.Int32
	joinBudget := 200 * time.Millisecond
	acceptor := acceptCommands(ctx, listener, disp, defaultCommandReadTimeout, joinBudget, func(time.Duration) { overruns.Add(1) })
	released := acceptor.released

	client, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { obs.LogCleanup(client.Close()) })
	if _, err = client.Write([]byte(`{"argv":["stuck"]}` + "\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the handler never started")
	}

	started := time.Now()
	cancel()
	select {
	case <-released:
	case <-time.After(5 * time.Second):
		t.Fatal("the command socket never released while a handler was stuck")
	}
	if elapsed := time.Since(started); elapsed > joinBudget+time.Second {
		t.Fatalf("the command socket released after %v with a stuck handler, want about %v", elapsed, joinBudget)
	}
	if got := overruns.Load(); got != 1 {
		t.Fatalf("the stuck handler was announced %d times, want exactly once", got)
	}
	probe, err := (&net.Dialer{}).DialContext(context.WithoutCancel(ctx), "unix", path)
	if err == nil {
		obs.LogCleanup(probe.Close())
		t.Fatal("the command socket still answers after release")
	}
}

func TestCommandSocketClosesIdleConnectionsOnOverrun(t *testing.T) {
	path := testSocketPath(t, "cmd.sock")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	listener, err := openSocket(ctx, clitext.NewMessages(), isolatedRuntimeDir(t), path)
	if err != nil {
		t.Fatal(err)
	}
	idle := dispatcherFunc(func(context.Context, []string) (string, error) { return "unused", nil })
	released := acceptCommands(ctx, listener, idle, defaultCommandReadTimeout, 200*time.Millisecond, func(time.Duration) {}).released
	client, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { obs.LogCleanup(client.Close()) })
	cancel()
	select {
	case <-released:
	case <-time.After(5 * time.Second):
		t.Fatal("the command socket never released with an idle connection open")
	}
	obs.LogCleanup(client.SetReadDeadline(time.Now().Add(2 * time.Second)))
	_, readErr := client.Read(make([]byte, 1))
	if netErr, ok := errors.AsType[net.Error](readErr); ok && netErr.Timeout() {
		t.Fatal("the idle connection stayed open after the join overrun: the handler still waits on it")
	}
}

func TestCommandSocketReportsNoOverrunWhenNothingIsRunning(t *testing.T) {
	path := testSocketPath(t, "cmd.sock")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	listener, err := openSocket(ctx, clitext.NewMessages(), isolatedRuntimeDir(t), path)
	if err != nil {
		t.Fatal(err)
	}
	idle := dispatcherFunc(func(context.Context, []string) (string, error) { return "unused", nil })
	var overruns atomic.Int32
	acceptor := acceptCommands(ctx, listener, idle, defaultCommandReadTimeout, time.Second, func(time.Duration) { overruns.Add(1) })
	cancel()
	select {
	case <-acceptor.released:
	case <-time.After(5 * time.Second):
		t.Fatal("the command socket never released with no connection")
	}
	if overruns.Load() != 0 {
		t.Fatal("a clean join announced an overrun")
	}
}

func TestCommandHandlersJoinLeavesNoGoroutineBehindWhenAHandlerNeverEnds(t *testing.T) {
	var handlers commandHandlers
	handlers.add()
	t.Cleanup(handlers.done)
	before := runtime.NumGoroutine()
	if handlers.joinWithin(10 * time.Millisecond) {
		t.Fatal("a handler that never ends joined")
	}
	waitUntil(t, "the join leaves no goroutine behind", func() bool {
		return runtime.NumGoroutine() <= before
	})
}

func TestCommandHandlersJoinWakesWhenTheHandlerEndsInsideTheBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var handlers commandHandlers
		handlers.add()
		budget := 2 * time.Second
		joined := make(chan bool, 1)
		started := time.Now()
		go func() { joined <- handlers.joinWithin(budget) }()
		synctest.Wait()
		handlers.done()
		if !<-joined {
			t.Fatal("join did not wake when the handler ended inside the budget")
		}
		if elapsed := time.Since(started); elapsed >= budget {
			t.Fatalf("join woke after %v, want before the %v deadline", elapsed, budget)
		}
	})
}

func TestCommandHandlersSecondBusyPeriodJoinWaitsForItsOwnHandler(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var handlers commandHandlers
		handlers.add()
		handlers.done()
		handlers.add()
		if handlers.joinWithin(50 * time.Millisecond) {
			t.Fatal("a second busy period joined at once while its handler still runs")
		}
		handlers.done()
	})
}
