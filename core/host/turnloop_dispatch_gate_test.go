package host

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

type fixedGate struct {
	reason   pause.Reason
	headroom uint64
	capped   bool
}

func (g fixedGate) Check(string) budget.Verdict {
	return budget.Verdict{Reason: g.reason, Headroom: g.headroom, Capped: g.capped}
}

func TestDispatchRefusedWhilePaused(t *testing.T) {
	a := &fanRecorder{}
	a.feed("hello")

	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)

	tap := newEmitRecorder()
	d := testDriver(driverNeeds{
		name:      "s1",
		following: followedBy(plugin.GatewaySet{Gateway: a, Reader: a}),
		link:      bridgelink.New(toBridge, fromBridge),
		publish:   tap.record,
		gate:      fixedGate{reason: pause.Cost},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stop := startDriver(ctx, t, d)

	awaitRefusalAcknowledged(t, tap)
	stop()
	select {
	case ev := <-toBridge:
		if ev.Body.Type() == contracts.EventInput {
			t.Fatalf("driver opened a turn while paused: wrote %+v", ev)
		}
	default:
	}
}

func TestDispatchProceedsWhenNotPaused(t *testing.T) {
	a := &fanRecorder{}
	a.feed("hello")

	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)

	d := testDriver(driverNeeds{
		name:      "s1",
		following: followedBy(plugin.GatewaySet{Gateway: a, Reader: a}),
		link:      bridgelink.New(toBridge, fromBridge),
		gate:      fixedGate{reason: 0},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)

	select {
	case in := <-toBridge:
		if in.Body.Type() != contracts.EventInput || eventview.Of(in).Text != "hello" {
			t.Fatalf("driver wrote %+v, want input/hello", in)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("driver did not open a turn when not paused")
	}
}

func TestPausedReachesEmitTap(t *testing.T) {
	a := &fanRecorder{}
	a.feed("hello")

	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)

	tap := newEmitRecorder()
	d := testDriver(driverNeeds{
		name:      "s1",
		following: followedBy(plugin.GatewaySet{Gateway: a, Reader: a}),
		link:      bridgelink.New(toBridge, fromBridge),
		publish:   tap.record,
		gate:      fixedGate{reason: pause.Cost},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)

	awaitSignal(t, tap.changed, "the publication shows a paused event with reason \"cost\"", func() bool {
		return tap.has(func(e contracts.Event) bool {
			paused, isPaused := e.Body.(contracts.PausedEvent)
			return isPaused && paused.Reason == "cost"
		})
	})
}

func TestRefusedInputAcknowledgedNotSilentlyDropped(t *testing.T) {
	a := &fanRecorder{}
	a.feed("spend more")

	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)

	tap := newEmitRecorder()
	d := testDriver(driverNeeds{
		name:      "s1",
		following: followedBy(plugin.GatewaySet{Gateway: a, Reader: a}),
		link:      bridgelink.New(toBridge, fromBridge),
		publish:   tap.record,
		gate:      fixedGate{reason: pause.Cost},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startDriver(ctx, t, d)

	awaitRefusalAcknowledged(t, tap)
}

type emitRecorder struct {
	mu      sync.Mutex
	events  []contracts.Event
	changed chan struct{}
}

func newEmitRecorder() *emitRecorder {
	return &emitRecorder{changed: make(chan struct{}, 1)}
}

func (k *emitRecorder) record(e contracts.Event) {
	k.mu.Lock()
	k.events = append(k.events, e)
	k.mu.Unlock()
	select {
	case k.changed <- struct{}{}:
	default:
	}
}

func (k *emitRecorder) has(match func(contracts.Event) bool) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	for index := range k.events {
		if match(k.events[index]) {
			return true
		}
	}
	return false
}

type refusalScan struct {
	paused  bool
	refused bool
}

func (k *emitRecorder) scanRefusal(t *testing.T) refusalScan {
	t.Helper()
	k.mu.Lock()
	defer k.mu.Unlock()
	var scan refusalScan
	for index := range k.events {
		e := &k.events[index]
		if e.Body.Type() == contracts.EventHuman {
			t.Fatalf("a turn was opened for input refused by the budget gate: %+v", *e)
		}
		scan.paused = scan.paused || e.Body.Type() == contracts.EventPaused
		scan.refused = scan.refused || (e.Body.Type() == contracts.EventStatus && strings.Contains(eventview.Of(*e).Text, "refus"))
	}
	return scan
}

func awaitRefusalAcknowledged(t *testing.T, tap *emitRecorder) {
	t.Helper()
	awaitSignal(t, tap.changed, "the publication shows both the paused and the refusal status", func() bool {
		scan := tap.scanRefusal(t)
		return scan.paused && scan.refused
	})
}
