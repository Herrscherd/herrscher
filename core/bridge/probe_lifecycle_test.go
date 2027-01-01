package bridge

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/memory"
)

type flushCounting struct {
	memory.Orchestrator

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
	engine := &captureBackend{reply: "ok"}
	factory := func(string) (backend.Backend, error) { return engine, nil }
	input := make(chan contracts.Event, 4)
	out := make(chan contracts.Event, 8)
	input <- contracts.Event{Body: contracts.InputEvent{Text: "where is the report"}}
	input <- probe("c6")
	close(input)
	if err := RunUntilClosed(context.Background(), testLogger(), Session{Channel: "chan", Dir: t.TempDir(), Skills: testSkills()}, factory, stubMemory{recall: "remembered fact"}, input, out); err != nil {
		t.Fatalf("RunUntilClosed: %v", err)
	}
	var answer contracts.ContextSizesEvent
	var found bool
	for len(out) > 0 {
		if sizes, isSizes := (<-out).Body.(contracts.ContextSizesEvent); isSizes && sizes.CallID == "c6" {
			answer, found = sizes, true
		}
	}
	if !found {
		t.Fatal("the seeded session did not answer the probe")
	}
	want := (len("remembered fact") + 3) / 4
	if got := partTokens(answer.Injected, contracts.ContextMemory); got != want {
		t.Fatalf("seeded session probe memory = %d tokens, want %d: the turn's recall was not kept as its last sizes", got, want)
	}
}

func TestContextProbeNeverFlushesTheRecallQueue(t *testing.T) {
	reads, forReads := 0, 0
	engine := &captureBackend{reply: "ok"}
	router := turnRouter{sink: &recordSink{}, backend: engine, orch: flushCounting{reads: &reads, forReads: &forReads}, aff: affordances{log: testLogger(), messages: testMessages(), caps: "the verbs", lastTurn: &turnSizes{}}}
	mustRoute(t, router, probe("c7"))
	if reads != 0 || forReads != 0 {
		t.Fatalf("a probe before any turn called Context %d times and ContextFor %d times, want 0 and 0: both flush the pending recall", reads, forReads)
	}
	mustRoute(t, router, contracts.Event{Body: contracts.InputEvent{Text: "first"}})
	readsBefore, forReadsBefore := reads, forReads
	mustRoute(t, router, probe("c8"))
	if reads != readsBefore || forReads != forReadsBefore {
		t.Fatalf("a probe after a turn called Context %d more times and ContextFor %d more times, want none", reads-readsBefore, forReads-forReadsBefore)
	}
}
