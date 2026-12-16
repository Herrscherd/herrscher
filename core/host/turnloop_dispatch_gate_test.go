package host

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type fixedGate struct {
	reason   state.PauseReason
	headroom uint64
	capped   bool
}

func (g fixedGate) Check(string) manager.BudgetCheck {
	return manager.BudgetCheck{Reason: g.reason, Headroom: g.headroom, Capped: g.capped}
}

func TestDispatchRefusedWhilePaused(t *testing.T) {
	a := &fanRecorder{}
	a.feed("hello")

	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)

	d.gate = fixedGate{reason: state.PausedCost}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)

	deadline := time.After(time.Second)
loop:
	for {
		select {
		case ev := <-toBridge:
			if ev.T == eventwire.EventInput {
				t.Fatalf("driver opened a turn while paused: wrote %+v", ev)
			}
		case <-deadline:
			break loop
		}
	}
}

func TestPausedReachesEmitTap(t *testing.T) {
	a := &fanRecorder{}
	a.feed("hello")

	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)

	d.gate = fixedGate{reason: state.PausedCost}
	var tapped []contracts.Event
	var mu sync.Mutex
	d.emitTap = func(e contracts.Event) {
		mu.Lock()
		tapped = append(tapped, e)
		mu.Unlock()
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)

	deadline := time.After(time.Second)
	for {
		mu.Lock()
		for _, e := range tapped {
			if e.T == eventwire.EventPaused && e.Text == "cost" {
				mu.Unlock()
				return
			}
		}
		mu.Unlock()
		select {
		case <-deadline:
			t.Fatal("emitTap never saw a paused event with reason \"cost\"")
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func TestRefusedInputAcknowledgedNotSilentlyDropped(t *testing.T) {
	a := &fanRecorder{}
	a.feed("spend more")

	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)

	d.gate = fixedGate{reason: state.PausedCost}
	tap := &refusalTap{}
	d.emitTap = tap.record

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)

	awaitRefusalAcknowledged(t, tap)
}

type refusalTap struct {
	mu     sync.Mutex
	events []contracts.Event
}

func (k *refusalTap) record(e contracts.Event) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.events = append(k.events, e)
}

type refusalScan struct {
	paused  bool
	refused bool
}

func (k *refusalTap) scanRefusal(t *testing.T) refusalScan {
	t.Helper()
	k.mu.Lock()
	defer k.mu.Unlock()
	var scan refusalScan
	for i := range k.events {
		e := k.events[i]
		if e.T == eventwire.EventHuman {
			t.Fatalf("a turn was opened for input refused by the budget gate: %+v", e)
		}
		scan.paused = scan.paused || e.T == eventwire.EventPaused
		scan.refused = scan.refused || (e.T == eventwire.EventStatus && strings.Contains(e.Text, "refus"))
	}
	return scan
}

func awaitRefusalAcknowledged(t *testing.T, tap *refusalTap) {
	t.Helper()
	deadline := time.After(time.Second)
	for {
		scan := tap.scanRefusal(t)
		if scan.paused && scan.refused {
			return
		}
		select {
		case <-deadline:
			t.Fatalf("did not see both paused and refusal status on emitTap: paused=%v refusalStatus=%v", scan.paused, scan.refused)
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func TestDispatchProceedsWhenNotPaused(t *testing.T) {
	a := &fanRecorder{}
	a.feed("hello")

	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: a, Reader: a}}, toBridge, fromBridge, io.Discard)

	d.gate = fixedGate{reason: 0}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)

	select {
	case in := <-toBridge:
		if in.T != eventwire.EventInput || in.Text != "hello" {
			t.Fatalf("driver wrote %+v, want input/hello", in)
		}
	case <-time.After(time.Second):
		t.Fatal("driver did not open a turn when not paused")
	}
}
