package host

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

func TestMoveRunsShutdownWaitsForTheRunningMove(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lifetime, cancel := context.WithCancel(context.Background())
		runs := newMoveRuns(lifetime)
		release := make(chan struct{})
		var returned atomic.Bool
		if !runs.start(func(ctx context.Context) {
			<-ctx.Done()
			<-release
			returned.Store(true)
		}) {
			t.Fatal("a move started before shutdown was refused")
		}
		cancel()
		stopped := runs.stopped()
		synctest.Wait()
		endedEarly := false
		select {
		case <-stopped:
			endedEarly = true
		default:
		}
		close(release)
		<-stopped
		if endedEarly {
			t.Fatal("shutdown ended while the running move had not returned")
		}
		if !returned.Load() {
			t.Fatal("shutdown ended before the running move returned")
		}
	})
}

func TestMoveRunsRefuseANewMoveOnceShutdownBegan(t *testing.T) {
	runs := newMoveRuns(context.Background())
	<-runs.stopped()
	if runs.start(func(context.Context) {}) {
		t.Fatal("a move started after shutdown began")
	}
}
