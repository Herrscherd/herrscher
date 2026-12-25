package host

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type dropFailingStore struct {
	*state.State

	fail     bool
	failEdit bool
}

func (s *dropFailingStore) DropParkedTurn(name, id string) (bool, error) {
	if s.fail {
		return false, errors.New("store unavailable")
	}
	return s.State.DropParkedTurn(name, id)
}

func (s *dropFailingStore) EditParkedTurn(name, id string, event contracts.Event) (bool, error) {
	if s.failEdit {
		return false, errors.New("store unavailable")
	}
	return s.State.EditParkedTurn(name, id, event)
}

func countAbandoned(sink *sinkRecorder) int {
	sink.mu.Lock()
	defer sink.mu.Unlock()
	n := 0
	for index := range sink.emitted {
		if sink.emitted[index].T == eventwire.EventAbandoned {
			n++
		}
	}
	return n
}

func awaitAbandoned(t *testing.T, sink *sinkRecorder, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for countAbandoned(sink) < want {
		if time.Now().After(deadline) {
			t.Fatalf("abandoned notices = %d, want %d", countAbandoned(sink), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func awaitParked(t *testing.T, d *sessionDriver) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !d.hasParked() {
		if time.Now().After(deadline) {
			t.Fatal("turn not parked")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestKeptTurnWhoseRemovalFailsDoesNotRun(t *testing.T) {
	st := openParkingState(t, filepath.Join(t.TempDir(), "state.json"), "s1")
	gate := &lockedGate{reason: pause.Cost}
	d, _ := recordedParkingDriver(st, gate)
	store := &dropFailingStore{State: st}
	d.parked = parkedturns.New(d.name, store)
	d.park(inputItem("hello"), pause.Cost)
	gate.set(0)
	d.resumeParked()
	item := awaitItem(t, d)

	store.fail = true
	if _, _, ok := d.prepareTurn(context.Background(), item); ok {
		t.Fatal("turn ran although its kept entry could not be removed")
	}
	if _, opened := d.mark.Current(); opened {
		t.Fatal("a turn opened although its kept entry stayed in the store")
	}
	if d.parked.Claimable() || len(d.parked.Waiting()) != 1 {
		t.Fatal("turn not held after its removal failed")
	}
	d.resumeParked()
	expectNoItem(t, d)

	store.fail = false
	d.resumeParkedOnTrigger()
	retried := awaitItem(t, d)
	if retried.parkID != item.parkID {
		t.Fatalf("retried turn %q, want the held turn %q", retried.parkID, item.parkID)
	}
}

func TestHeldDayTurnDoesNotArmReliefAgain(t *testing.T) {
	st := openParkingState(t, filepath.Join(t.TempDir(), "state.json"), "s1")
	gate := &lockedGate{reason: pause.DayCost}
	d, _ := recordedParkingDriver(st, gate)
	store := &dropFailingStore{State: st, fail: true}
	d.parked = parkedturns.New(d.name, store)
	d.park(inputItem("hello"), pause.DayCost)
	gate.set(0)
	d.resumeParked()
	item := awaitItem(t, d)
	if _, _, ok := d.prepareTurn(context.Background(), item); ok {
		t.Fatal("turn ran although its kept entry could not be removed")
	}
	for range 3 {
		if d.parked.ClaimableAfter(pause.DayCost) {
			t.Fatal("held turn offered to day relief")
		}
		d.resumeParked()
		expectNoItem(t, d)
	}
}

func TestRelaunchableKeptTurnIsServedBeforeNewerMessage(t *testing.T) {
	d, _, _ := newParkingDriver(t, &switchGate{})
	d.park(inputItem("old"), pause.Cost)
	if err := d.enqueue(inputItem("new")); err != nil {
		t.Fatal(err)
	}
	item, ok := d.nextQueued()
	if !ok || item.ev.Text != "old" {
		t.Fatalf("next = %q, %v; want the relaunchable kept turn first", item.ev.Text, ok)
	}
	item, ok = d.nextQueued()
	if !ok || item.ev.Text != "new" {
		t.Fatalf("next = %q, %v; want the newer message second", item.ev.Text, ok)
	}
}

func TestInterruptRemovesRelaunchedQueuedTurnWithNotice(t *testing.T) {
	st := openParkingState(t, filepath.Join(t.TempDir(), "state.json"), "s1")
	d, sink := recordedParkingDriver(st, &switchGate{})
	d.park(inputItem("old"), pause.Cost)
	d.resumeParked()
	if err := d.enqueue(inputItem("plain")); err != nil {
		t.Fatal(err)
	}
	d.Interrupt()
	if d.hasParked() {
		t.Fatal("relaunched turn still kept after an interrupt")
	}
	item, ok := d.queue.Take()
	if !ok || item.ev.Text != "plain" {
		t.Fatalf("after interrupt = %q, %v; want the ordinary message kept", item.ev.Text, ok)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)
	awaitAbandoned(t, sink, 1)
}

func TestKeptTurnIsListedAndDroppedByIdentifier(t *testing.T) {
	st := openParkingState(t, filepath.Join(t.TempDir(), "state.json"), "s1")
	d, sink := recordedParkingDriver(st, &switchGate{reason: pause.Cost})
	d.park(inputItem("kept"), pause.Cost)
	views := d.queueViews()
	if len(views) != 1 || !views[0].Kept {
		t.Fatalf("queue views = %+v, want one kept turn", views)
	}
	id := views[0].ID
	if err := d.dropMessage(context.Background(), id); err != nil {
		t.Fatalf("dropMessage(%q): %v", id, err)
	}
	if d.hasParked() {
		t.Fatal("dropped kept turn still in the store")
	}
	if got := countAbandoned(sink); got != 1 {
		t.Fatalf("abandoned notices = %d, want 1 at removal", got)
	}
	if err := d.dropMessage(context.Background(), id); !errors.Is(err, turnqueue.ErrNotWaiting) {
		t.Fatalf("second drop = %v, want turnqueue.ErrNotWaiting", err)
	}
}

func TestKeptRefusalEmitsNoAbandonUntilRemoved(t *testing.T) {
	st := openParkingState(t, filepath.Join(t.TempDir(), "state.json"), "s1")
	gate := &lockedGate{reason: pause.Cost}
	d, sink := recordedParkingDriver(st, gate)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)
	if err := d.enqueue(inputItem("hello")); err != nil {
		t.Fatal(err)
	}
	awaitRefusalStatus(t, sink)
	if got := countAbandoned(sink); got != 0 {
		t.Fatalf("abandoned notices while kept = %d, want 0", got)
	}
	if err := d.dropMessage(context.Background(), d.parked.All()[0].ID); err != nil {
		t.Fatal(err)
	}
	if got := countAbandoned(sink); got != 1 {
		t.Fatalf("abandoned notices after removal = %d, want 1", got)
	}
}

func TestAcceptancePathSettlesTheKeptTurn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	gate := &lockedGate{reason: pause.Cost}
	first, _ := recordedParkingDriver(openParkingState(t, path, "s1"), gate)
	first.park(inputItem("hello"), pause.Cost)
	gate.set(0)
	first.resumeParked()
	item := awaitItem(t, first)
	if _, _, ok := first.prepareTurn(context.Background(), item); !ok {
		t.Fatal("turn not accepted")
	}

	restarted, _ := recordedParkingDriver(openParkingState(t, path, "s1"), gate)
	restarted.resumeParked()
	expectNoItem(t, restarted)
	if got := len(restarted.parked.All()); got != 0 {
		t.Fatalf("kept turns after an accepted run and a restart = %d, want 0", got)
	}
}

func TestParkingAfterStartArmsDayRelief(t *testing.T) {
	st := openParkingState(t, filepath.Join(t.TempDir(), "state.json"), "s1")
	gate := &lockedGate{reason: pause.DayCost}
	d, _ := recordedParkingDriver(st, gate)
	var armed atomic.Int32
	d.onDayCapParked = func() { armed.Add(1) }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)
	if err := d.enqueue(inputItem("hello")); err != nil {
		t.Fatal(err)
	}
	awaitParked(t, d)
	deadline := time.Now().Add(10 * time.Second)
	for armed.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := armed.Load(); got != 1 {
		t.Fatalf("day relief armed %d times by a parked turn, want 1", got)
	}
}

func TestPumpRunsRelaunchableKeptTurnBeforeNewerMessage(t *testing.T) {
	d, toBridge, _ := newParkingDriver(t, &switchGate{})
	d.park(inputItem("old"), pause.Cost)
	if err := d.enqueue(inputItem("new")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)
	select {
	case ev := <-toBridge:
		if ev.Text != "old" {
			t.Fatalf("pump ran %q first, want the relaunchable kept turn", ev.Text)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no turn reached the bridge")
	}
}

func relayWithRelaunchedKeptTurn(t *testing.T, store func(*state.State) parkedturns.Store) (*relayFixture, *state.State, string) {
	t.Helper()
	st := mentionState(t)
	fx := newRelayFixtureOver(t, st)
	fx.lead.gate = &switchGate{}
	fx.lead.parked = parkedturns.New(fx.lead.name, store(st))
	fx.worker.parked = parkedturns.New(fx.worker.name, st)
	if !fx.lead.park(inputItem("relis"), pause.DayCost) {
		t.Fatal("the refused turn was not kept")
	}
	fx.lead.resumeParked()
	waiting := fx.lead.queue.Messages()
	if len(waiting) != 1 || waiting[0].Item.parkID == "" {
		t.Fatalf("parent queue = %v, want the relaunched kept turn", queuedTexts(fx.lead))
	}
	return fx, st, waiting[0].ID
}

func TestAKeptTurnMovedToAChildIsNoLongerKeptByItsParent(t *testing.T) {
	fx, st, messageID := relayWithRelaunchedKeptTurn(t, func(st *state.State) parkedturns.Store { return st })
	if err := (queueFamily{sessions: fx.table}).moveToChild(t.Context(), fx.lead, messageID, "worker", "relis"); err != nil {
		t.Fatal(err)
	}
	if kept := st.ParkedTurns("lead"); len(kept) != 0 {
		t.Fatalf("the parent still keeps %v and would run the moved turn again", kept)
	}
	moved := fx.worker.queue.Messages()
	if len(moved) != 1 || moved[0].Item.parkID != "" || moved[0].Item.resumed || fx.worker.supersededResume(moved[0].Item) {
		t.Fatalf("child queue = %+v, want one ordinary turn", moved)
	}
}

func TestAKeptTurnTheStoreCannotForgetIsNotMovedToAChild(t *testing.T) {
	fx, _, messageID := relayWithRelaunchedKeptTurn(t, func(st *state.State) parkedturns.Store { return &dropFailingStore{State: st, fail: true} })
	if err := (queueFamily{sessions: fx.table}).moveToChild(t.Context(), fx.lead, messageID, "worker", "relis"); err == nil {
		t.Fatal("a turn still kept by its parent was moved")
	}
	if moved := queuedTexts(fx.worker); len(moved) != 0 {
		t.Fatalf("child queue = %v, want nothing", moved)
	}
	waiting := fx.lead.queue.Messages()
	if len(waiting) != 1 || waiting[0].ID != messageID || waiting[0].Item.parkID == "" {
		t.Fatalf("parent queue = %+v, want the kept turn unchanged", waiting)
	}
}

type resumingStore struct {
	*state.State

	resume  func()
	resumed chan struct{}
}

func (s *resumingStore) AddParkedTurn(name string, turn parkedturns.Turn, limit int) (bool, error) {
	kept, err := s.State.AddParkedTurn(name, turn, limit)
	go func() {
		defer close(s.resumed)
		s.resume()
	}()
	select {
	case <-s.resumed:
	case <-time.After(50 * time.Millisecond):
	}
	return kept, err
}

func TestACapRaisedWhileATurnIsBeingKeptRelaunchesItOnce(t *testing.T) {
	st := openParkingState(t, filepath.Join(t.TempDir(), "state.json"), "s1")
	d, _, _ := parkingDriverOn(st, "s1", &switchGate{})
	store := &resumingStore{State: st, resume: d.resumeParked, resumed: make(chan struct{})}
	d.parked = parkedturns.New(d.name, store)

	if !d.park(inputItem("human"), pause.Cost) {
		t.Fatal("refused turn not kept")
	}
	select {
	case <-store.resumed:
	case <-time.After(5 * time.Second):
		t.Fatal("the relaunch never finished")
	}
	d.resumeParked()
	if waiting := d.queue.Len(); waiting != 1 {
		t.Fatalf("the kept turn waits %d times in the queue, want once", waiting)
	}
}

func awaitRefusalStatus(t *testing.T, sink *sinkRecorder) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for countStatus(sink) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the refusal was never announced")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func countStatus(sink *sinkRecorder) int {
	sink.mu.Lock()
	defer sink.mu.Unlock()
	n := 0
	for index := range sink.emitted {
		if sink.emitted[index].T == eventwire.EventStatus {
			n++
		}
	}
	return n
}

func drainInputs(toBridge <-chan contracts.Event) int {
	n := 0
	for {
		select {
		case ev := <-toBridge:
			if ev.T == eventwire.EventInput {
				n++
			}
		default:
			return n
		}
	}
}

func TestInterruptWhileARelaunchedTurnWaitsForTheSlotDiscardsIt(t *testing.T) {
	st := openParkingState(t, filepath.Join(t.TempDir(), "state.json"), "s1")
	d, toBridge, _ := parkingDriverOn(st, "s1", &switchGate{})
	d.park(inputItem("kept"), pause.Cost)
	if !d.claimTurn() {
		t.Fatal("the turn slot is busy")
	}
	item, ok := d.nextQueued()
	if !ok || !item.resumed {
		t.Fatal("the kept turn was not relaunched")
	}
	done := make(chan bool, 1)
	go func() { done <- d.handleQueued(context.Background(), item) }()
	d.Interrupt()
	d.releaseClaim()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the relaunched turn ran after an interrupt")
	}
	if n := drainInputs(toBridge); n != 0 {
		t.Fatalf("inputs sent to the bridge = %d, want 0", n)
	}
	if d.hasParked() {
		t.Fatal("the interrupted turn is still kept")
	}
	expectDrop(t, d, clitext.TurnParkInterrupted)
}

func TestQueueDropKeepsTheTurnWhenTheStoreRefuses(t *testing.T) {
	base := openParkingState(t, filepath.Join(t.TempDir(), "state.json"), "s1")
	store := &dropFailingStore{State: base, fail: true}
	d, sink := recordedParkingDriver(base, &switchGate{})
	d.parked = parkedturns.New(d.name, store)
	d.park(inputItem("kept"), pause.Cost)
	d.resumeParked()
	id := d.queue.Messages()[0].ID
	err := d.dropMessage(context.Background(), id)
	if !errors.Is(err, errQueueKeptNotSaved) {
		t.Fatalf("drop = %v, want errQueueKeptNotSaved", err)
	}
	if waiting := d.queue.Len(); waiting != 1 {
		t.Fatalf("queued after the refusal = %d, want the turn kept in the queue", waiting)
	}
	if got := countAbandoned(sink); got != 0 {
		t.Fatalf("abandoned notices after the refusal = %d, want 0", got)
	}
	store.fail = false
	if err := d.dropMessage(context.Background(), id); err != nil {
		t.Fatalf("drop once the store works = %v", err)
	}
	if got := countAbandoned(sink); got != 1 {
		t.Fatalf("abandoned notices after removal = %d, want 1", got)
	}
}

func TestInterruptRemovalRetriedAtTheNextTriggerDoesNotReturnAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	base := openParkingState(t, path, "s1")
	store := &dropFailingStore{State: base, fail: true}
	d, _ := recordedParkingDriver(base, &switchGate{})
	d.parked = parkedturns.New(d.name, store)
	d.park(inputItem("kept"), pause.Cost)
	d.Interrupt()
	if len(base.ParkedTurns("s1")) != 1 {
		t.Fatal("the store lost the turn before its removal succeeded")
	}
	store.fail = false
	d.resumeParkedOnTrigger()
	if len(base.ParkedTurns("s1")) != 0 {
		t.Fatal("the trigger did not retry the store removal")
	}
	restarted, _ := recordedParkingDriver(openParkingState(t, path, "s1"), &switchGate{})
	restarted.resumeParkedOnTrigger()
	if restarted.queue.Len() != 0 || restarted.parked.Claimable() {
		t.Fatal("the interrupted turn came back after a restart")
	}
}

func TestEditOfARelaunchedKeptTurnSurvivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	d, _ := recordedParkingDriver(openParkingState(t, path, "s1"), &switchGate{})
	d.park(inputItem("old"), pause.Cost)
	d.resumeParked()
	id := d.queue.Messages()[0].ID
	if err := d.editQueued(id, "new"); err != nil {
		t.Fatalf("edit = %v", err)
	}
	restarted, _ := recordedParkingDriver(openParkingState(t, path, "s1"), &switchGate{})
	item, ok := restarted.nextQueued()
	if !ok || item.ev.Text != "new" {
		t.Fatalf("after a restart the turn reads %q, want the edited text", item.ev.Text)
	}
}

func TestEditOfAKeptTurnWhoseStoreRefusesChangesNothing(t *testing.T) {
	base := openParkingState(t, filepath.Join(t.TempDir(), "state.json"), "s1")
	store := &dropFailingStore{State: base, failEdit: true}
	d, _ := recordedParkingDriver(base, &switchGate{})
	d.parked = parkedturns.New(d.name, store)
	d.park(inputItem("old"), pause.Cost)
	d.resumeParked()
	id := d.queue.Messages()[0].ID
	if err := d.editQueued(id, "new"); !errors.Is(err, errQueueKeptNotSaved) {
		t.Fatalf("edit = %v, want errQueueKeptNotSaved", err)
	}
	if text := d.queue.Messages()[0].Item.ev.Text; text != "old" {
		t.Fatalf("queued text = %q, want the unchanged text", text)
	}
}

func TestEveryDiscardWaitingForTheLoopArrives(t *testing.T) {
	st := openParkingState(t, filepath.Join(t.TempDir(), "state.json"), "s1")
	d, sink := recordedParkingDriver(st, &switchGate{})
	const rounds = 3
	for range rounds {
		for range parkedturns.Limit {
			d.park(inputItem("kept"), pause.Cost)
		}
		d.Interrupt()
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)
	awaitAbandoned(t, sink, rounds*parkedturns.Limit)
}

func TestDropOfAKeptTurnBeingRelaunchedIsRefused(t *testing.T) {
	st := openParkingState(t, filepath.Join(t.TempDir(), "state.json"), "s1")
	d, sink := recordedParkingDriver(st, &switchGate{})
	d.park(inputItem("kept"), pause.Cost)
	kept := d.parked.All()
	d.claimParked()
	if err := d.dropMessage(context.Background(), kept[0].ID); !errors.Is(err, turnqueue.ErrNotWaiting) {
		t.Fatalf("drop of a turn being relaunched = %v, want turnqueue.ErrNotWaiting", err)
	}
	if len(st.ParkedTurns("s1")) != 1 || countAbandoned(sink) != 0 {
		t.Fatal("the relaunched turn was dropped")
	}
}
