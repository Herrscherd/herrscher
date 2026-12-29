package host

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type lockedGate struct {
	mu     sync.Mutex
	reason pause.Reason
}

func (g *lockedGate) Check(string) budget.Verdict {
	g.mu.Lock()
	defer g.mu.Unlock()
	return budget.Verdict{Reason: g.reason}
}

func (g *lockedGate) set(reason pause.Reason) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.reason = reason
}

func openParkingState(t *testing.T, path, session string) *state.State {
	t.Helper()
	st, err := state.LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if _, ok := st.FindSession(session); !ok {
		if err := st.AddSessionInSlot(state.Session{Name: session, Person: authz.LocalPersonID, Vendor: "banyan", Cmd: "banyan"}, nil); err != nil {
			t.Fatalf("AddSessionInSlot: %v", err)
		}
	}
	return st
}

func newParkingDriver(t *testing.T, gate budgetGate) (*live.Session, chan contracts.Event, chan contracts.Event) {
	t.Helper()
	return newNamedParkingDriver(t, "s1", gate)
}

func newNamedParkingDriver(t *testing.T, name string, gate budgetGate) (*live.Session, chan contracts.Event, chan contracts.Event) {
	t.Helper()
	st := openParkingState(t, filepath.Join(t.TempDir(), "state.json"), name)
	return parkingDriverOn(st, name, gate)
}

func parkingDriverOn(kept parkedturns.Store, name string, gate budgetGate) (*live.Session, chan contracts.Event, chan contracts.Event) {
	a := &fanRecorder{}
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	d := testDriver(driverNeeds{
		name:      name,
		following: followedBy(plugin.GatewaySet{Gateway: a, Reader: a}),
		link:      bridgelink.New(toBridge, fromBridge),
		gate:      gate,
		kept:      kept,
	})
	return d, toBridge, fromBridge
}

func recordedParkingDriver(kept parkedturns.Store, gate budgetGate) (*live.Session, *sinkRecorder) {
	needs, sink := recordedParkingNeeds(kept, gate)
	return testDriver(needs), sink
}

func recordedParkingNeeds(kept parkedturns.Store, gate budgetGate) (driverNeeds, *sinkRecorder) {
	sink := &sinkRecorder{}
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	return driverNeeds{
		name:      "s1",
		following: followedBy(plugin.GatewaySet{Gateway: sink, Reader: sink}),
		link:      bridgelink.New(toBridge, fromBridge),
		gate:      gate,
		kept:      kept,
	}, sink
}

func keepRefusedTurn(t *testing.T, d *live.Session, text string, reason pause.Reason) {
	t.Helper()
	before := keptTurns(d)
	d.Backlog.RefuseTurn(t.Context(), inputFrame(text), reason)
	if keptTurns(d) != before+1 {
		t.Fatalf("the refused turn %q is not kept", text)
	}
}

func keptTurns(d *live.Session) int {
	kept := 0
	for _, message := range d.Backlog.Waiting() {
		if message.Kept {
			kept++
		}
	}
	return kept
}

func awaitKept(t *testing.T, d *live.Session) {
	t.Helper()
	awaitSignal(t, pollEvery(t, 5*time.Millisecond), "the refused turn is kept", func() bool { return keptTurns(d) > 0 })
}

func awaitItem(t *testing.T, d *live.Session) backlog.Item {
	t.Helper()
	awaitSignal(t, pollEvery(t, 5*time.Millisecond), "a turn is relaunched", func() bool { return d.Backlog.Len() > 0 })
	return mustTake(t, d.Backlog)
}

func expectNoItem(t *testing.T, d *live.Session) {
	t.Helper()
	if waiting := d.Backlog.Len(); waiting != 0 {
		t.Fatalf("%d turns relaunched, want none", waiting)
	}
}
