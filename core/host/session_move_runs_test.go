package host

import (
	"context"
	"runtime"
	"sync/atomic"
	"testing"
)

func TestMoveRunsShutdownWaitsForTheRunningMove(t *testing.T) {
	lifetime, cancel := context.WithCancel(context.Background())
	runs := newMoveRuns(lifetime)
	release := make(chan struct{})
	cancelled := make(chan struct{})
	var returned atomic.Bool
	if !runs.start(func(ctx context.Context) {
		<-ctx.Done()
		close(cancelled)
		<-release
		returned.Store(true)
	}) {
		t.Fatal("a move started before shutdown was refused")
	}
	cancel()
	<-cancelled
	stopped := runs.stopped()
	runtime.Gosched()
	close(release)
	awaitSignal(t, stopped, "shutdown ends", func() bool { return isClosed(stopped) })
	if !returned.Load() {
		t.Fatal("shutdown ended before the running move returned")
	}
}

func TestMoveRunsRefuseANewMoveOnceShutdownBegan(t *testing.T) {
	runs := newMoveRuns(context.Background())
	<-runs.stopped()
	if runs.start(func(context.Context) {}) {
		t.Fatal("a move started after shutdown began")
	}
}
