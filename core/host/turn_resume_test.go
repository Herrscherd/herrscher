package host

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"sync"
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

func openParkingState(t *testing.T, path, session string) *state.State {
	t.Helper()
	st, err := state.LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if _, ok := st.FindSession(session); !ok {
		if err := st.AddSessionInSlot(state.Session{Name: session, Person: state.LocalPersonID, Vendor: "banyan", Cmd: "banyan"}, nil); err != nil {
			t.Fatalf("AddSessionInSlot: %v", err)
		}
	}
	return st
}

func newParkingDriver(t *testing.T, gate budgetGate) (*sessionDriver, chan contracts.Event, chan contracts.Event) {
	t.Helper()
	return newNamedParkingDriver(t, "s1", gate)
}

func newNamedParkingDriver(t *testing.T, name string, gate budgetGate) (*sessionDriver, chan contracts.Event, chan contracts.Event) {
	t.Helper()
	st := openParkingState(t, filepath.Join(t.TempDir(), "state.json"), name)
	return parkingDriverOn(st, name, gate)
}

func parkingDriverOn(st *state.State, name string, gate budgetGate) (*sessionDriver, chan contracts.Event, chan contracts.Event) {
	a := &fanRecorder{}
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), name, []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)
	d.gate = gate
	d.parkStore = st
	return d, toBridge, fromBridge
}

func inputItem(text string) queued {
	return queued{ev: contracts.Event{T: eventwire.EventInput, Text: text}}
}

func seedItem(task, turnID string) queued {
	return queued{ev: contracts.Event{T: eventwire.EventInput, Who: authorSeed, Text: task, TurnID: turnID}}
}

func expectDrop(t *testing.T, d *sessionDriver, key messageKey) {
	t.Helper()
	select {
	case drop := <-d.drops:
		if drop.key != key {
			t.Fatalf("drop key = %q, want %q", drop.key, key)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("no drop notice %q", key)
	}
}

func (d *sessionDriver) hasParked() bool {
	return len(d.durableParked()) > 0
}

func TestParkedTurnWaitsWhileTheCapStillTrips(t *testing.T) {
	gate := &switchGate{reason: state.PausedCost}
	d, _, _ := newParkingDriver(t, gate)
	d.park(inputItem("hello"), state.PausedCost)
	d.resumeParked()
	if _, ok := d.queue.take(); ok {
		t.Fatal("parked turn resumed while the cap still trips")
	}
	gate.reason = 0
	d.resumeParked()
	item, ok := d.queue.take()
	if !ok || !item.resumed || item.ev.Text != "hello" {
		t.Fatalf("resumed item = %+v, %v; want the parked hello marked resumed", item, ok)
	}
}

func TestParkedTurnResumesOnlyOnce(t *testing.T) {
	d, _, _ := newParkingDriver(t, &switchGate{})
	d.park(inputItem("hello"), state.PausedCost)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d.resumeParked()
		}()
	}
	wg.Wait()
	if _, ok := d.queue.take(); !ok {
		t.Fatal("parked turn not resumed")
	}
	if _, ok := d.queue.take(); ok {
		t.Fatal("parked turn resumed twice by two simultaneous raises")
	}
}

func TestParkedTurnsResumeInArrivalOrder(t *testing.T) {
	d, _, _ := newParkingDriver(t, &switchGate{})
	d.park(inputItem("one"), state.PausedCost)
	d.park(inputItem("two"), state.PausedCost)
	d.park(inputItem("three"), state.PausedCost)
	d.resumeParked()
	for _, want := range []string{"one", "two", "three"} {
		item, ok := d.queue.take()
		if !ok || item.ev.Text != want {
			t.Fatalf("relaunched %q, %v; want %q next", item.ev.Text, ok, want)
		}
	}
}

func TestParkingIsBoundedAndRefusesTheOverflow(t *testing.T) {
	d, _, _ := newParkingDriver(t, &switchGate{})
	for range maxParkedTurns {
		if !d.park(inputItem("kept"), state.PausedCost) {
			t.Fatal("turn refused below the bound")
		}
	}
	if d.park(inputItem("overflow"), state.PausedCost) {
		t.Fatal("turn parked beyond the bound")
	}
	if len(d.durableParked()) != maxParkedTurns {
		t.Fatalf("parked %d turns, want the bound %d", len(d.durableParked()), maxParkedTurns)
	}
}

func TestRelaunchedTurnsGoBeforeTheMessagesThatArrivedLater(t *testing.T) {
	d, _, _ := newParkingDriver(t, &switchGate{})
	d.park(inputItem("alice"), state.PausedCost)
	d.park(inputItem("bob"), state.PausedCost)
	if err := d.queue.push(nil, inputItem("carol"), nil); err != nil {
		t.Fatal(err)
	}
	d.resumeParked()
	for _, want := range []string{"alice", "bob", "carol"} {
		item, ok := d.queue.take()
		if !ok || item.ev.Text != want {
			t.Fatalf("took %q, %v; want %q next", item.ev.Text, ok, want)
		}
	}
}

func TestMessageArrivingWhileTheCapHoldsQueuesBehindTheParkedTurn(t *testing.T) {
	gate := &switchGate{reason: state.PausedCost}
	d, _, _ := newParkingDriver(t, gate)
	d.park(inputItem("old"), state.PausedCost)
	if err := d.enqueue(inputItem("new")); err != nil {
		t.Fatal(err)
	}
	if item, ok := d.queue.take(); !ok || item.ev.Text != "new" {
		t.Fatalf("took %+v, %v; want the new message while the cap holds", item, ok)
	}
	if !d.hasParked() {
		t.Fatal("parked turn dropped by a newer message")
	}
	gate.reason = 0
	d.resumeParked()
	if item, ok := d.queue.take(); !ok || item.ev.Text != "old" {
		t.Fatalf("took %+v, %v; want the parked old message first once the cap lifts", item, ok)
	}
}

func TestInterruptDiscardsTheParkedTurnWithANotice(t *testing.T) {
	d, _, _ := newParkingDriver(t, &switchGate{})
	d.park(inputItem("hello"), state.PausedCost)
	d.Interrupt()
	if d.hasParked() {
		t.Fatal("parked turn kept after an interrupt")
	}
	expectDrop(t, d, msgTurnParkInterrupted)
}

func TestDiscardWithAFullNoticeQueueIsCountedAsUndelivered(t *testing.T) {
	d, _, _ := newParkingDriver(t, &switchGate{})
	for range parkedDropCapacity {
		d.drops <- parkedDrop{}
	}
	d.discard(inputItem("lost"), msgTurnParkInterrupted, discardInterrupted)
	loss := d.held.undelivered[0]
	if loss == nil || loss.count != 1 {
		t.Fatalf("undelivered count = %+v, want one notice counted for gateway 0", loss)
	}
}

func TestResumedTurnSupersededOnlyByAnInterrupt(t *testing.T) {
	d, _, _ := newParkingDriver(t, &switchGate{})
	d.park(inputItem("old"), state.PausedCost)
	d.resumeParked()
	item, _ := d.queue.take()
	if d.supersededResume(item) {
		t.Fatal("fresh resumed turn reported as superseded")
	}
	d.interrupts.Add(1)
	if !d.supersededResume(item) {
		t.Fatal("resumed turn kept after an interrupt")
	}
	if d.supersededResume(inputItem("plain")) {
		t.Fatal("a turn that was never resumed reported as superseded")
	}
}

func TestTurnStartTracksTheOpenTurn(t *testing.T) {
	d, _, _ := newParkingDriver(t, &switchGate{})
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
	d, toBridge, fromBridge := newParkingDriver(t, &switchGate{})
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
	d, _, _ := newParkingDriver(t, &switchGate{})
	d.name = "s1"
	table.register("s1", d)
	d.park(inputItem("hello"), state.PausedCost)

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
	first, _, _ := newNamedParkingDriver(t, "a", &switchGate{})
	second, _, _ := newNamedParkingDriver(t, "b", &switchGate{})
	table.register("a", first)
	table.register("b", second)
	first.park(inputItem("one"), state.PausedCost)
	second.park(inputItem("two"), state.PausedCost)

	table.resumeParkedTurns()
	if _, ok := first.queue.take(); !ok {
		t.Fatal("session a not resumed after the day cap changed")
	}
	if _, ok := second.queue.take(); !ok {
		t.Fatal("session b not resumed after the day cap changed")
	}
}

func TestRefusedTurnIsParkedUntilTheCapLifts(t *testing.T) {
	gate := &switchGate{reason: state.PausedCost}
	d, _, _ := newParkingDriver(t, gate)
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
	d.resumeParked()
	item, ok := d.queue.take()
	if !ok || item.ev.Text != "hello" {
		t.Fatalf("relaunched %+v, %v; want the refused hello once the cap lifts", item, ok)
	}
}

func TestRefusedSeedIsNotParked(t *testing.T) {
	d, _, _ := newParkingDriver(t, &switchGate{reason: state.PausedCost})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan bool, 1)
	go func() { done <- d.handleQueued(ctx, seedItem("task", "t1")) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("refused seed blocked")
	}
	if d.hasParked() {
		t.Fatal("refused orchestrated seed parked, its caller already received the refusal")
	}
}

func TestRefusedSeedReturnsItsRefusalAtOnce(t *testing.T) {
	d, _, _ := newParkingDriver(t, &switchGate{reason: state.PausedCost})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)
	done := make(chan error, 1)
	go func() {
		_, err := d.SeedAndWait(context.Background(), "task")
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, errSeedRefusedBudget) {
			t.Fatalf("SeedAndWait error = %v, want the budget refusal", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("refused seed left its caller waiting for the timeout")
	}
}

func TestInterruptedResumeIsDroppedBeforeItRuns(t *testing.T) {
	d, toBridge, _ := newParkingDriver(t, &switchGate{})
	item := inputItem("old")
	item.resumed = true
	item.interrupts = 1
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
	expectDrop(t, d, msgTurnParkInterrupted)
}

func TestRelaunchedTurnReplyIsNotDeliveredToAWaitingSeed(t *testing.T) {
	gate := &switchGate{reason: state.PausedCost}
	d, toBridge, fromBridge := newParkingDriver(t, gate)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)
	if err := d.enqueue(inputItem("human")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for !d.hasParked() {
		if time.Now().After(deadline) {
			t.Fatal("refused human turn not parked")
		}
		time.Sleep(10 * time.Millisecond)
	}

	gate.reason = 0
	d.resumeParked()
	select {
	case in := <-toBridge:
		if in.T != eventwire.EventInput || in.Text != "human" {
			t.Fatalf("bridge got %+v, want the relaunched human turn first", in)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("relaunched turn never reached the bridge")
	}

	seedGetsItsOwnReply(t, d, toBridge, fromBridge, deadline.Add(10*time.Second))
}

func TestHumanTurnIsNotDeliveredToAWaitingSeed(t *testing.T) {
	d, toBridge, fromBridge := newParkingDriver(t, &switchGate{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)
	if err := d.enqueue(inputItem("hello")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-toBridge:
	case <-time.After(10 * time.Second):
		t.Fatal("human turn never reached the bridge")
	}

	got := make(chan string, 1)
	go func() {
		r, err := d.SeedAndWait(context.Background(), "seed")
		if err != nil {
			r = err.Error()
		}
		got <- r
	}()
	waitForPendingReply(t, d, time.Now().Add(10*time.Second))
	fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "human-answer", Done: true}
	select {
	case in := <-toBridge:
		if in.Text != "seed" {
			t.Fatalf("bridge got %+v, want the seed next", in)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("seed never reached the bridge")
	}
	fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "seed-answer", Done: true}
	select {
	case r := <-got:
		if r != "seed-answer" {
			t.Fatalf("seed received %q, want its own answer", r)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("seed caller never returned")
	}
}

func waitForPendingReply(t *testing.T, d *sessionDriver, deadline time.Time) {
	t.Helper()
	for {
		d.seenMu.Lock()
		waiting := d.pendingReply != nil
		d.seenMu.Unlock()
		if waiting {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("caller never started waiting for its reply")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func seedGetsItsOwnReply(t *testing.T, d *sessionDriver, toBridge, fromBridge chan contracts.Event, deadline time.Time) {
	t.Helper()
	got := make(chan string, 1)
	go func() {
		r, err := d.SeedAndWait(context.Background(), "task2")
		if err != nil {
			r = err.Error()
		}
		got <- r
	}()
	waitForPendingReply(t, d, deadline)
	fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "answer-to-human", Done: true}
	select {
	case in := <-toBridge:
		if in.Text != "task2" {
			t.Fatalf("bridge got %+v, want task2 next", in)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("task2 never reached the bridge")
	}
	fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "answer-to-task2", Done: true}
	select {
	case r := <-got:
		if r != "answer-to-task2" {
			t.Fatalf("caller of task2 received %q, want its own answer (MISROUTE if the relaunched turn's answer)", r)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("caller of task2 never returned")
	}
}
