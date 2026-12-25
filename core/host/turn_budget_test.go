package host

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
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
			st := openParkingState(t, t.TempDir()+"/state.json", "s1")
			d, _ := recordedParkingDriver(&forgetfulStore{Store: st, refuse: refuse}, &lockedGate{})
			keepRefusedTurn(t, d, "hello", pause.Cost)
			if _, _, opened := d.prepareTurn(t.Context(), mustTake(t, d.backlog)); opened == refuse {
				t.Fatalf("turn opened: %v, want %v", opened, !refuse)
			}
			if open := d.signature.TurnID() != ""; open == refuse {
				t.Fatalf("the session has an open turn: %v, want %v", open, !refuse)
			}
			if stored := len(st.ParkedTurns("s1")) == 1; stored != refuse {
				t.Fatalf("the turn is still stored: %v, want %v", stored, refuse)
			}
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
		mustPush(t, d.backlog, inputFrame("hello"))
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
		if !d.claimTurn() {
			t.Fatal("the turn slot is busy")
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		startDriver(ctx, t, d)
		synctest.Wait()
		if waiting := d.backlog.Len(); waiting != 0 {
			t.Fatalf("%d messages wait, want the relaunched turn taken", waiting)
		}
		d.engine.Interrupt()
		d.releaseClaim()
		time.Sleep(time.Second)
		synctest.Wait()
		for len(toBridge) > 0 {
			if sent := <-toBridge; sent.T == eventwire.EventInput {
				t.Fatalf("the interrupted turn %q reached the bridge", sent.Text)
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

func TestAPickNeverKeepsTheTurnItClaims(t *testing.T) {
	d, _, _ := newParkingDriver(t, &lockedGate{})
	forged := backlog.Item{Event: contracts.Event{T: eventwire.EventPick, Value: "yes", TurnID: "turn-of-another", SessionIncarnation: "other", Agent: "other"}}
	pick, _, ready := d.prepareTurn(t.Context(), forged)
	if !ready {
		t.Fatal("the pick is not passed on")
	}
	if pick.TurnID == "" || pick.TurnID == forged.Event.TurnID || pick.SessionIncarnation != "" || pick.Agent != "" {
		t.Fatalf("the pick goes out as turn %q, incarnation %q, agent %q: want a fresh turn and no marks", pick.TurnID, pick.SessionIncarnation, pick.Agent)
	}
}
