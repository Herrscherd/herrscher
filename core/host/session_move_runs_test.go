package host

import (
	"context"
	"testing"
	"time"
)

func TestMoveRunsShutdownWaitsForTheRunningMove(t *testing.T) {
	lifetime, cancel := context.WithCancel(context.Background())
	runs := newMoveRuns(lifetime)
	release := make(chan struct{})
	cancelled := make(chan struct{})
	if !runs.start(func(ctx context.Context) {
		<-ctx.Done()
		close(cancelled)
		<-release
	}) {
		t.Fatal("a move started before shutdown was refused")
	}
	cancel()
	<-cancelled
	stopped := runs.stopped()
	select {
	case <-stopped:
		t.Fatal("shutdown went on while a move was still running")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown did not end once the move returned")
	}
}

func TestMoveRunsRefuseANewMoveOnceShutdownBegan(t *testing.T) {
	runs := newMoveRuns(context.Background())
	<-runs.stopped()
	if runs.start(func(context.Context) {}) {
		t.Fatal("a move started after shutdown began")
	}
}
