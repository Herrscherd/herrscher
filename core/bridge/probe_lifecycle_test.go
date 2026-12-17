package bridge

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/probewire"
)

type flushCounting struct {
	contracts.Orchestrator

	reads    *int
	forReads *int
}

func (m flushCounting) Context(context.Context) string {
	*m.reads++
	return "remembered fact"
}

func (m flushCounting) ContextFor(context.Context, string, int) string {
	*m.forReads++
	return "remembered fact"
}

func (flushCounting) Observe(context.Context, contracts.Prompt, string) error { return nil }

func TestSeededSessionProbeKeepsTheSizesOfItsLastTurn(t *testing.T) {
	backend := &captureBackend{reply: "ok"}
	factory := func(string) (contracts.Backend, error) { return backend, nil }
	input := make(chan contracts.Event, 4)
	out := make(chan contracts.Event, 8)
	input <- contracts.Event{T: eventwire.EventInput, Text: "where is the report"}
	input <- probewire.Probe("c6")
	close(input)
	if err := RunUntilClosedIn(context.Background(), testLogger(), t.TempDir(), nil, nil, factory, stubMemory{recall: "remembered fact"}, "chan", input, out); err != nil {
		t.Fatalf("RunUntilClosedIn: %v", err)
	}
	var answer contracts.Event
	var found bool
	for len(out) > 0 {
		if event := <-out; event.T == probewire.EventSizes && event.Who == "c6" {
			answer, found = event, true
		}
	}
	if !found {
		t.Fatal("the seeded session did not answer the probe")
	}
	want := contextwindow.EstimateTokens("remembered fact")
	if got := partTokens(answer.Injected, contracts.ContextMemory); got != want {
		t.Fatalf("seeded session probe memory = %d tokens, want %d: the turn's recall was not kept as its last sizes", got, want)
	}
}

func TestContextProbeNeverFlushesTheRecallQueue(t *testing.T) {
	reads, forReads := 0, 0
	backend := &captureBackend{reply: "ok"}
	router := turnRouter{sink: &recordSink{}, backend: backend, orch: flushCounting{reads: &reads, forReads: &forReads}, aff: affordances{log: testLogger(), messages: testMessages(), caps: "the verbs", lastTurn: &turnSizes{}}}
	mustRoute(t, router, probewire.Probe("c7"))
	if reads != 0 || forReads != 0 {
		t.Fatalf("a probe before any turn called Context %d times and ContextFor %d times, want 0 and 0: both flush the pending recall", reads, forReads)
	}
	mustRoute(t, router, contracts.Event{T: eventwire.EventInput, Text: "first"})
	readsBefore, forReadsBefore := reads, forReads
	mustRoute(t, router, probewire.Probe("c8"))
	if reads != readsBefore || forReads != forReadsBefore {
		t.Fatalf("a probe after a turn called Context %d more times and ContextFor %d more times, want none", reads-readsBefore, forReads-forReadsBefore)
	}
}
