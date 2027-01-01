package host

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestClosedSessionNoticesItsKeptTurns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := openParkingState(t, path, "s1")
	gate := &lockedGate{reason: pause.Cost}
	d, sink := recordedParkingDriver(st, gate)
	table := newSessionTable(tableNeeds{messages: clitext.NewMessages(), store: st})
	table.register(d)
	keepRefusedTurn(t, d, "hello", pause.Cost)

	notifyKept := table.KeptTurnsAbandonment("s1")
	table.unregister(d)
	if _, err := st.RemoveSession("s1"); err != nil {
		t.Fatalf("RemoveSession: %v", err)
	}
	notifyKept(context.Background())

	abandoned := sink.abandoned()
	if len(abandoned) != 1 || abandoned[0] != "hello" {
		t.Fatalf("abandoned notices = %q, want [hello]", abandoned)
	}
	if got := st.ParkedTurns("s1"); len(got) != 0 {
		t.Fatalf("kept turns of a closed session = %d, want 0", len(got))
	}
}

func TestRunningTurnExposesItsStartWhileOpen(t *testing.T) {
	d, toBridge, fromBridge := newParkingDriver(t, &lockedGate{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)
	if err := d.Backlog.Send(inputFrame("hello")); err != nil {
		t.Fatal(err)
	}
	select {
	case in := <-toBridge:
		if in.Body.Type() != contracts.EventInput {
			t.Fatalf("bridge got %+v, want the input", in)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the turn never reached the bridge")
	}
	if _, ok := d.Engine.StartedAt(); !ok {
		t.Fatal("running turn reports no start")
	}
	fromBridge <- contracts.Event{Body: contracts.ReplyEvent{Text: "fini"}}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, ok := d.Engine.StartedAt(); !ok {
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
	table := newSessionTable(tableNeeds{messages: clitext.NewMessages(), store: st})
	d, _, _ := newParkingDriver(t, &lockedGate{})
	table.register(d)
	keepRefusedTurn(t, d, "hello", pause.Cost)

	table.ResumeParkedTurn("s1")
	expectNoItem(t, d)

	st.Sessions[0].Archived = false
	table.ResumeParkedTurn("s1")
	mustTake(t, d.Backlog)
}

func TestTableResumesEveryParkedTurnAfterADayCapChange(t *testing.T) {
	table := idleTable()
	table.store.Sessions = []state.Session{{Name: "a"}, {Name: "b"}}
	first, _, _ := newNamedParkingDriver(t, "a", &lockedGate{})
	second, _, _ := newNamedParkingDriver(t, "b", &lockedGate{})
	table.register(first)
	table.register(second)
	keepRefusedTurn(t, first, "one", pause.Cost)
	keepRefusedTurn(t, second, "two", pause.Cost)

	table.resumeParkedTurns()
	if first.Backlog.Len() != 1 {
		t.Fatal("the first session is not resumed after the day cap changed")
	}
	if second.Backlog.Len() != 1 {
		t.Fatal("the second session is not resumed after the day cap changed")
	}
}

func TestRefusedSeedReturnsItsRefusalAtOnce(t *testing.T) {
	d, _, _ := newParkingDriver(t, &lockedGate{reason: pause.Cost})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)
	done := make(chan error, 1)
	go func() {
		_, err := d.Backlog.Ask(context.Background(), backlog.Seed{Task: "task", TurnID: turn.NewID()})
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, backlog.ErrRefusedBudget) {
			t.Fatalf("SeedAndWait error = %v, want the budget refusal", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("refused seed left its caller waiting for the timeout")
	}
}

func TestRelaunchedTurnReplyIsNotDeliveredToAWaitingSeed(t *testing.T) {
	gate := &lockedGate{reason: pause.Cost}
	d, toBridge, fromBridge := newParkingDriver(t, gate)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)
	if err := d.Backlog.Send(inputFrame("human")); err != nil {
		t.Fatal(err)
	}
	awaitKept(t, d)

	gate.set(0)
	d.Backlog.Resume()
	select {
	case in := <-toBridge:
		if in.Body.Type() != contracts.EventInput || eventview.Of(in).Text != "human" {
			t.Fatalf("bridge got %+v, want the relaunched human turn first", in)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("relaunched turn never reached the bridge")
	}

	seedGetsItsOwnReply(t, d, toBridge, fromBridge)
}

func seedGetsItsOwnReply(t *testing.T, d *live.Session, toBridge, fromBridge chan contracts.Event) {
	t.Helper()
	got := make(chan string, 1)
	go func() {
		r, err := d.Backlog.Ask(context.Background(), backlog.Seed{Task: "task2", TurnID: turn.NewID()})
		if err != nil {
			r = err.Error()
		}
		got <- r
	}()
	awaitSignal(t, pollEvery(t, 5*time.Millisecond), "the seed waits", func() bool { return d.Backlog.Len() == 1 })
	fromBridge <- contracts.Event{Body: contracts.ReplyEvent{Text: "answer-to-human"}}
	select {
	case in := <-toBridge:
		if eventview.Of(in).Text != "task2" {
			t.Fatalf("bridge got %+v, want task2 next", in)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("task2 never reached the bridge")
	}
	fromBridge <- contracts.Event{Body: contracts.ReplyEvent{Text: "answer-to-task2"}}
	select {
	case r := <-got:
		if r != "answer-to-task2" {
			t.Fatalf("caller of task2 received %q, want its own answer (MISROUTE if the relaunched turn's answer)", r)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("caller of task2 never returned")
	}
}

func TestHumanTurnIsNotDeliveredToAWaitingSeed(t *testing.T) {
	d, toBridge, fromBridge := newParkingDriver(t, &lockedGate{})
	startDriver(t.Context(), t, d)
	if err := d.Backlog.Send(inputFrame("hello")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-toBridge:
	case <-time.After(10 * time.Second):
		t.Fatal("human turn never reached the bridge")
	}
	seedGetsItsOwnReply(t, d, toBridge, fromBridge)
}
