package presence

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
)

func openAll(t *testing.T, r *rig, names ...string) {
	t.Helper()
	mustPut(r.records, names...)
	for _, name := range names {
		if err := r.openAlone(t.Context(), name); err != nil {
			t.Fatal(err)
		}
	}
}

func neverLeaving(t *testing.T) func(string) *testRoom {
	t.Helper()
	stay := make(chan struct{})
	t.Cleanup(func() { close(stay) })
	return func(string) *testRoom { return heldRoom(stay) }
}

func TestStopLiveClosesEachRoomOnceAndForgetsNoAgent(t *testing.T) {
	r := newRig(t)
	names := []string{"stop-one", "stop-two"}
	openAll(t, r, names...)

	r.StopLive()

	for _, name := range names {
		if room := r.records.lastRoom(name); !isClosed(room.closed) || !isClosed(room.left) {
			t.Fatalf("session %s kept its room open after the stop", name)
		}
	}
	if got := r.bridges.stopped.all(); len(got) != 0 {
		t.Fatalf("stopped bridges = %v, want none: the agents are left to the supervisor", got)
	}
}

func TestNothingOpensOnceStopped(t *testing.T) {
	stops := map[string]func(*rig){
		"StopLive": func(r *rig) { r.StopLive() },
		"Close":    func(r *rig) { r.Close() },
	}
	for title, stop := range stops {
		t.Run(title, func(t *testing.T) {
			r := newRig(t)
			mustPut(r.records, "late")

			stop(r)

			if err := r.openAlone(t.Context(), "late"); !errors.Is(err, ErrClosed) {
				t.Fatalf("opening after the stop = %v, want ErrClosed", err)
			}
			if got := r.records.opened("late"); len(got) != 0 {
				t.Fatalf("a room was opened after the stop: %d", len(got))
			}
			if r.isLive("late") {
				t.Fatal("a session opened after the stop is live")
			}
		})
	}
}

func TestStopLiveSharesOneGraceAcrossBlockedSessions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var warnings warntest.Buffer
		r := newRig(t, warningTo(&warnings))
		r.records.furnish = neverLeaving(t)
		names := []string{"slow-a", "slow-b", "slow-c", "slow-d", "slow-e", "slow-f"}
		openAll(t, r, names...)

		started := time.Now()
		r.StopLive()
		if elapsed := time.Since(started); elapsed > 2*rigGrace {
			t.Fatalf("StopLive with %d blocked sessions took %v, want one grace of %v shared by their ends and one by their openings", len(names), elapsed, rigGrace)
		}
		awaitWarningsQuiet(t, r.Keeper)
		for _, name := range names {
			if !strings.Contains(warnings.String(), sessionOverrunText(r, name)) {
				t.Fatalf("session %s, still ending, was not announced: %q", name, warnings.String())
			}
		}
	})
}

func TestStopLiveJoinsAStartupItNoLongerTracksAsLive(t *testing.T) {
	r := newRig(t)
	startCtx, stopStart := context.WithCancel(t.Context())
	defer stopStart()
	done := make(chan struct{})
	r.trackStartup(startupRun{name: "retired", cancel: stopStart, done: done})
	var ended atomic.Bool
	go func() {
		defer close(done)
		<-startCtx.Done()
		ended.Store(true)
	}()

	r.StopLive()

	if !ended.Load() {
		t.Fatal("StopLive returned while a startup goroutine was still running")
	}
}

func TestStopLiveDoesNotHoldOnAStartupThatNeverEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var warnings warntest.Buffer
		r := newRig(t, warningTo(&warnings))
		r.trackStartup(startupRun{name: "blocked", cancel: func() {}, done: make(chan struct{})})

		started := time.Now()
		r.StopLive()

		if elapsed := time.Since(started); elapsed > rigGrace {
			t.Fatalf("StopLive held on a blocked startup for %v, want at most the grace of %v", elapsed, rigGrace)
		}
		awaitWarningsQuiet(t, r.Keeper)
		if !strings.Contains(warnings.String(), sessionOverrunText(r, "blocked")) {
			t.Fatalf("the startup that never ends was not announced: %q", warnings.String())
		}
	})
}

func TestStuckStopCannotHoldTheLifecycleBeyondTheGrace(t *testing.T) {
	retirements := map[string]func(r *rig){
		"retire": func(r *rig) { r.retire("stuck") },
		"retire an unreachable session": func(r *rig) {
			r.mu.Lock()
			done := r.live["stuck"].done
			r.mu.Unlock()
			if warn, retired := r.retireUnreachable("stuck", done); retired {
				warn()
			}
		},
	}
	for title, retire := range retirements {
		t.Run(title, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := newRig(t)
				openAll(t, r, "stuck")
				stuck := make(chan struct{})
				release := sync.OnceFunc(func() { close(stuck) })
				defer release()
				r.bridges.stop = func(string) error {
					<-stuck
					return nil
				}

				started := time.Now()
				retire(r)
				if elapsed := time.Since(started); elapsed > rigGrace {
					t.Fatalf("a stuck stop held the retirement for %v, want at most the grace of %v", elapsed, rigGrace)
				}
				if r.isLive("stuck") {
					t.Fatal("the session whose bridge does not stop stayed live")
				}
				if !r.lifecycle.TryLock() {
					t.Fatal("the lifecycle stays locked after the retirement returned")
				}
				r.lifecycle.Unlock()

				release()
				r.Close()
			})
		})
	}
}

func TestRetirementDoesNotHoldTheTableWhileWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.records.furnish = neverLeaving(t)
		openAll(t, r, "wedged")

		returned := make(chan struct{})
		go func() {
			defer close(returned)
			r.retire("wedged")
		}()
		synctest.Wait()
		if !r.mu.TryLock() {
			t.Fatal("the table of live sessions is held while a wedged teardown is awaited")
		}
		r.mu.Unlock()

		<-returned
		if r.isLive("wedged") {
			t.Fatal("the name of the wedged session was never released")
		}
	})
}

func TestStopLiveIsBoundedWhenTheWarningWriterStalls(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newStalledRig(t)

		started := time.Now()
		r.StopLive()
		if elapsed := time.Since(started); elapsed >= rigGrace {
			t.Fatalf("StopLive took %v behind a stalled warning writer, want less than the grace of %v", elapsed, rigGrace)
		}
	})
}

type stalledRig struct {
	*rig

	writer *warntest.Gate
	logs   *warntest.Log
}

func newStalledRig(t *testing.T) *stalledRig {
	t.Helper()
	logger, logs := warntest.NewLogger(nil)
	writer := warntest.NewGate("stalled")
	t.Cleanup(writer.Open)
	r := newRig(t, warningTo(writer), func(setup *rigSetup) { setup.Log = logger })
	if _, err := io.WriteString(r.needs.Sink, "stalled\n"); !errors.Is(err, warnsink.ErrLate) {
		t.Fatalf("write returned %v, want warnsink.ErrLate", err)
	}
	return &stalledRig{rig: r, writer: writer, logs: logs}
}

func TestAnOverrunBehindAFrozenWriterIsLostOrLoggedButNeverBoth(t *testing.T) {
	stops := map[string]func(*rig){
		"StopLive then Close": func(r *rig) {
			r.StopLive()
			r.Close()
		},
		"Close alone": func(r *rig) { r.Close() },
	}
	for title, stop := range stops {
		t.Run(title, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := newStalledRig(t)

				stop(r.rig)
				synctest.Wait()

				counted := warntest.NotConfirmedLines(r.logs.String())
				if len(counted) != 1 {
					t.Fatalf("lines of unconfirmed warnings = %q, want one", counted)
				}
				lost, unconfirmed := warntest.Field(counted[0], "lost"), warntest.Field(counted[0], "unconfirmed")
				if lost != "1" || unconfirmed != "1" {
					t.Fatalf("the overrun behind a frozen writer was counted lost=%s unconfirmed=%s, want each loss announced", lost, unconfirmed)
				}
				r.writer.Open()
				awaitWarningsQuiet(t, r.Keeper)
				if strings.Contains(r.writer.Out.String(), keeperOverrunText(r.rig)) {
					t.Fatalf("the overrun was written and also counted as lost=%s", lost)
				}
			})
		})
	}
}

func TestRepeatedStopsDoNotAccumulateWaiters(t *testing.T) {
	files := []string{"presence/stopping.go", "inflight/group.go", "inflight/window.go"}
	r := newRig(t, within(20*time.Millisecond))
	end := r.acceptFails.Begin()
	defer end()

	r.awaitInFlight()
	before := warntest.GoroutinesCreatedIn(files...)
	for range 50 {
		r.awaitInFlight()
	}
	if grown := warntest.GoroutinesCreatedIn(files...) - before; grown > 5 {
		t.Fatalf("50 stops left %d goroutines behind", grown)
	}
}
