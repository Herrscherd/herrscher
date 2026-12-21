package host

import (
	"context"
	"io"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type switchGate struct {
	reason state.PauseReason
}

func (g *switchGate) Check(string) manager.BudgetCheck {
	return manager.BudgetCheck{Reason: g.reason}
}

func newParkingDriver(gate budgetGate) (*sessionDriver, chan contracts.Event, chan contracts.Event) {
	a := &fanRecorder{}
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)
	d.gate = gate
	return d, toBridge, fromBridge
}

func inputItem(text string) queued {
	return queued{ev: contracts.Event{T: eventwire.EventInput, Text: text}}
}

func TestParkedTurnWaitsWhileTheCapStillTrips(t *testing.T) {
	gate := &switchGate{reason: state.PausedCost}
	d, _, _ := newParkingDriver(gate)
	d.park(inputItem("hello"))
	if _, ok := d.takeParked(); ok {
		t.Fatal("parked turn resumed while the cap still trips")
	}
	gate.reason = 0
	item, ok := d.takeParked()
	if !ok {
		t.Fatal("parked turn not resumed once the cap is lifted")
	}
	if !item.resumed || item.ev.Text != "hello" {
		t.Fatalf("resumed item = %+v, want the parked hello marked resumed", item)
	}
}

func TestParkedTurnResumesOnlyOnce(t *testing.T) {
	d, _, _ := newParkingDriver(&switchGate{})
	d.park(inputItem("hello"))
	if _, ok := d.takeParked(); !ok {
		t.Fatal("parked turn not resumed")
	}
	if _, ok := d.takeParked(); ok {
		t.Fatal("parked turn resumed twice")
	}
}

func TestNewInputSupersedesTheParkedTurn(t *testing.T) {
	d, _, _ := newParkingDriver(&switchGate{})
	d.park(inputItem("old"))
	if err := d.enqueueAttempt(inputItem("new")); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.takeParked(); ok {
		t.Fatal("parked turn replayed after a newer message arrived")
	}
}

func TestNonInputDoesNotSupersedeTheParkedTurn(t *testing.T) {
	d, _, _ := newParkingDriver(&switchGate{})
	d.park(inputItem("hello"))
	if err := d.enqueueAttempt(queued{ev: contracts.Event{T: eventwire.EventCompactNow}}); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.takeParked(); !ok {
		t.Fatal("a compaction request cancelled the parked turn")
	}
}

func TestResumedTurnSupersededByNewerInputOrInterrupt(t *testing.T) {
	d, _, _ := newParkingDriver(&switchGate{})
	d.park(inputItem("old"))
	item, _ := d.takeParked()
	if d.supersededResume(item) {
		t.Fatal("fresh resumed turn reported as superseded")
	}
	d.interrupts.Add(1)
	if !d.supersededResume(item) {
		t.Fatal("resumed turn kept after an interrupt")
	}

	d2, _, _ := newParkingDriver(&switchGate{})
	d2.park(inputItem("old"))
	item2, _ := d2.takeParked()
	d2.inputs.Add(1)
	if !d2.supersededResume(item2) {
		t.Fatal("resumed turn kept after a newer input")
	}

	if d.supersededResume(inputItem("plain")) {
		t.Fatal("a turn that was never resumed reported as superseded")
	}
}

func TestTurnStartTracksTheOpenTurn(t *testing.T) {
	d, _, _ := newParkingDriver(&switchGate{})
	if _, ok := d.TurnStartedAt(); ok {
		t.Fatal("idle session reports a running turn")
	}
	at := time.Date(2026, 12, 21, 9, 30, 0, 0, time.UTC)
	d.openTurn(at)
	if got, ok := d.TurnStartedAt(); !ok || !got.Equal(at) {
		t.Fatalf("TurnStartedAt = %v, %v; want %v, true", got, ok, at)
	}
	d.closeTurn()
	if _, ok := d.TurnStartedAt(); ok {
		t.Fatal("closed turn still reports a start")
	}
}

func TestRunningTurnExposesItsStartWhileOpen(t *testing.T) {
	d, toBridge, fromBridge := newParkingDriver(&switchGate{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)
	if err := d.enqueue(inputItem("hello")); err != nil {
		t.Fatal(err)
	}
	select {
	case in := <-toBridge:
		if in.T != eventwire.EventInput {
			t.Fatalf("bridge got %+v, want the input", in)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the turn never reached the bridge")
	}
	if _, ok := d.TurnStartedAt(); !ok {
		t.Fatal("running turn reports no start")
	}
	fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "fini", Done: true}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, ok := d.TurnStartedAt(); !ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("finished turn still reports a start")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestTableResumesParkedTurnOnlyForLiveSessions(t *testing.T) {
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	st.Sessions = []state.Session{{Name: "s1", Archived: true}}
	table := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	table.store = st
	d, _, _ := newParkingDriver(&switchGate{})
	d.name = "s1"
	table.register("s1", d)
	d.park(inputItem("hello"))

	table.ResumeParkedTurn("s1")
	if _, ok := d.queue.take(); ok {
		t.Fatal("parked turn of an archived session was resumed")
	}

	st.Sessions[0].Archived = false
	table.ResumeParkedTurn("s1")
	if _, ok := d.queue.take(); !ok {
		t.Fatal("parked turn of a live session was not resumed")
	}
}

func TestTableResumesEveryParkedTurnAfterADayCapChange(t *testing.T) {
	table := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	first, _, _ := newParkingDriver(&switchGate{})
	first.name = "a"
	second, _, _ := newParkingDriver(&switchGate{})
	second.name = "b"
	table.register("a", first)
	table.register("b", second)
	first.park(inputItem("one"))
	second.park(inputItem("two"))

	table.resumeParkedTurns()
	if _, ok := first.queue.take(); !ok {
		t.Fatal("session a not resumed after the day cap changed")
	}
	if _, ok := second.queue.take(); !ok {
		t.Fatal("session b not resumed after the day cap changed")
	}
}

func (d *sessionDriver) hasParked() bool {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	return d.parked != nil
}

func TestRefusedTurnIsParkedUntilTheCapLifts(t *testing.T) {
	gate := &switchGate{reason: state.PausedCost}
	d, _, _ := newParkingDriver(gate)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)
	if err := d.enqueue(inputItem("hello")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for !d.hasParked() {
		if time.Now().After(deadline) {
			t.Fatal("refused turn not parked")
		}
		time.Sleep(10 * time.Millisecond)
	}
	gate.reason = 0
	item, ok := d.takeParked()
	if !ok || item.ev.Text != "hello" {
		t.Fatalf("takeParked = %+v, %v; want the refused hello once the cap lifts", item, ok)
	}
}

func TestSupersededResumeIsDroppedBeforeItRuns(t *testing.T) {
	d, toBridge, _ := newParkingDriver(&switchGate{})
	item := inputItem("old")
	item.resumed = true
	item.resumeSeq = 7
	done := make(chan bool, 1)
	go func() { done <- d.handleQueued(context.Background(), item) }()
	select {
	case handled := <-done:
		if !handled {
			t.Fatal("superseded resume not handled")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("superseded resume blocked instead of being dropped")
	}
	select {
	case <-toBridge:
		t.Fatal("superseded resume reached the bridge")
	default:
	}
}
