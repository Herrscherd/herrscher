package host

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

type forgetfulStore struct {
	parkedturns.Store

	refuse bool
}

func (s *forgetfulStore) DropParkedTurn(session, id string) (bool, error) {
	if s.refuse {
		return false, errors.New("store unavailable")
	}
	return s.Store.DropParkedTurn(session, id)
}

func (r *sinkRecorder) abandoned() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return abandonedTexts(r.emitted)
}

func TestAKeptTurnOpensOnlyOnceTheStoreForgotIt(t *testing.T) {
	for name, refuse := range map[string]bool{"forgotten": false, "still stored": true} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				st := openParkingState(t, t.TempDir()+"/state.json", "s1")
				needs, _ := recordedParkingNeeds(&forgetfulStore{Store: st, refuse: refuse}, &lockedGate{})
				agent := newStandInAgent()
				needs.link = agent.link()
				d := testDriver(needs)
				keepRefusedTurn(t, d, "hello", pause.Cost)
				d.Backlog.Resume()
				startDriver(t.Context(), t, d)
				synctest.Wait()
				if opened := len(agent.heard) != 0; opened == refuse {
					t.Fatalf("turn opened: %v, want %v", opened, !refuse)
				}
				if open := d.Signature.TurnID() != ""; open == refuse {
					t.Fatalf("the session has an open turn: %v, want %v", open, !refuse)
				}
				if stored := len(st.ParkedTurns("s1")) == 1; stored != refuse {
					t.Fatalf("the turn is still stored: %v, want %v", stored, refuse)
				}
			})
		})
	}
}

func TestATurnTheDayCapRefusesIsKeptAndArmsTheDayRelief(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := openParkingState(t, t.TempDir()+"/state.json", "s1")
		needs, sink := recordedParkingNeeds(st, &lockedGate{reason: pause.DayCost})
		var armed atomic.Int32
		needs.onDayCapParked = func() { armed.Add(1) }
		d := testDriver(needs)
		startDriver(t.Context(), t, d)
		mustPush(t, d.Backlog, inputFrame("hello"))
		synctest.Wait()
		if kept := keptTurns(d); kept != 1 {
			t.Fatalf("%d kept turns, want the refused one", kept)
		}
		if got := armed.Load(); got != 1 {
			t.Fatalf("the day relief is armed %d times, want once", got)
		}
		if got := sink.abandoned(); len(got) != 0 {
			t.Fatalf("abandoned %q, want nothing while the turn is kept", got)
		}
	})
}

func TestInterruptWhileARelaunchedTurnWaitsForTheSlotDiscardsIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := openParkingState(t, t.TempDir()+"/state.json", "s1")
		needs, sink := recordedParkingNeeds(st, &lockedGate{})
		toBridge := make(chan contracts.Event, 4)
		needs.link = bridgelink.New(toBridge, make(chan contracts.Event, 4))
		d := testDriver(needs)
		keepRefusedTurn(t, d, "kept", pause.Cost)
		release, claimed := d.Engine.Claim()
		if !claimed {
			t.Fatal("the turn slot is busy")
		}
		d.Backlog.Resume()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		startDriver(ctx, t, d)
		synctest.Wait()
		if waiting := d.Backlog.Len(); waiting != 0 {
			t.Fatalf("%d messages wait, want the relaunched turn taken", waiting)
		}
		d.Engine.Interrupt()
		release()
		time.Sleep(time.Second)
		synctest.Wait()
		for len(toBridge) > 0 {
			if sent := <-toBridge; sent.Body.Type() == contracts.EventInput {
				t.Fatalf("the interrupted turn %q reached the bridge", eventview.Of(sent).Text)
			}
		}
		if kept := len(st.ParkedTurns("s1")); kept != 0 {
			t.Fatalf("%d turns are still kept after the interruption", kept)
		}
		if got := sink.abandoned(); len(got) != 1 || got[0] != "kept" {
			t.Fatalf("abandoned %q, want the interrupted turn once", got)
		}
	})
}
