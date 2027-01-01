package bridge

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
)

type countingMemory struct {
	memory.Orchestrator

	recall string
	reads  *int
}

func (m countingMemory) Context(context.Context) string {
	*m.reads++
	return m.recall
}

func (countingMemory) Observe(context.Context, contracts.Prompt, string) error { return nil }

func mustRoute(t *testing.T, router turnRouter, event contracts.Event) {
	t.Helper()
	if err := router.route(context.Background(), event, i18n.English); err != nil {
		t.Fatalf("route %s: %v", event.Body.Type(), err)
	}
}

func probe(callID string) contracts.Event {
	return contracts.Event{Body: contracts.ContextProbeEvent{CallID: callID}}
}

func sizesOf(t *testing.T, event contracts.Event) contracts.ContextSizesEvent {
	t.Helper()
	sizes, isSizes := event.Body.(contracts.ContextSizesEvent)
	if !isSizes {
		t.Fatalf("event = %+v, want the context sizes", event)
	}
	return sizes
}

func partTokens(parts []contracts.InjectedPart, part contracts.ContextPart) int {
	for _, p := range parts {
		if p.Part == part {
			return p.Tokens
		}
	}
	return -1
}

func TestContextProbeReportsTheSizesOfTheTurnThatWasSent(t *testing.T) {
	backend := &captureBackend{reply: "ok"}
	sink := &recordSink{}
	router := turnRouter{sink: sink, backend: backend, orch: stubMemory{recall: "remembered fact"}, aff: affordances{log: testLogger(), messages: testMessages(), caps: "the verbs", lastTurn: &turnSizes{}}}
	mustRoute(t, router, contracts.Event{Body: contracts.InputEvent{Text: "where is the report"}})
	mustRoute(t, router, probe("c4"))
	answer := sizesOf(t, sink.events[len(sink.events)-1])
	if answer.CallID != "c4" {
		t.Fatalf("probe answer = %+v, want the sizes for call c4", answer)
	}
	if !strings.Contains(backend.contexts[0], "remembered fact") {
		t.Fatalf("the turn did not send the recall: %q", backend.contexts[0])
	}
	want := (len("remembered fact") + 3) / 4
	if got := partTokens(answer.Injected, contracts.ContextMemory); got != want {
		t.Fatalf("memory part = %d tokens, want %d, the size of the recall the turn sent", got, want)
	}
}

func TestContextProbeBeforeAnyTurnEstimatesTheHostBlocks(t *testing.T) {
	reads := 0
	backend := &captureBackend{reply: "ok"}
	sink := &recordSink{}
	router := turnRouter{sink: sink, backend: backend, orch: countingMemory{recall: "remembered fact", reads: &reads}, aff: affordances{log: testLogger(), messages: testMessages(), caps: "the verbs", lastTurn: &turnSizes{}}}
	mustRoute(t, router, probe("c2"))
	answer := sizesOf(t, sink.events[len(sink.events)-1])
	if answer.CallID != "c2" {
		t.Fatalf("probe answer = %+v, want the sizes for call c2", answer)
	}
	if partTokens(answer.Injected, contracts.ContextCapabilities) <= 0 {
		t.Fatalf("before any turn the capabilities block must be estimated, got %+v", answer.Injected)
	}
	if partTokens(answer.Injected, contracts.ContextMemory) != 0 || reads != 0 {
		t.Fatalf("before any turn the memory is unknown without consuming it: part %d, reads %d", partTokens(answer.Injected, contracts.ContextMemory), reads)
	}
	if len(backend.texts) != 0 {
		t.Fatalf("a probe ran the backend on %v", backend.texts)
	}
}

func TestContextProbeLeavesTheRecallForTheNextTurn(t *testing.T) {
	reads := 0
	backend := &captureBackend{reply: "ok"}
	router := turnRouter{sink: &recordSink{}, backend: backend, orch: countingMemory{recall: "remembered fact", reads: &reads}, aff: affordances{log: testLogger(), messages: testMessages(), lastTurn: &turnSizes{}}}
	mustRoute(t, router, probe("c3"))
	if reads != 0 {
		t.Fatalf("a probe read the memory %d times, want 0: it would consume the recall of the next turn", reads)
	}
	mustRoute(t, router, contracts.Event{Body: contracts.InputEvent{Text: "first"}})
	if reads != 1 || !strings.Contains(backend.contexts[0], "remembered fact") {
		t.Fatalf("the next turn read the memory %d times and sent %q, want the recall once", reads, backend.contexts[0])
	}
}

func TestContextProbeLeavesTheLedgerAlone(t *testing.T) {
	ledger := newContextLedger(true)
	before := ledger.generation
	runContextProbe(&recordSink{}, affordances{log: testLogger(), messages: testMessages(), ledger: ledger, lastTurn: &turnSizes{}}, i18n.English, contracts.ContextProbeEvent{CallID: "c1"})
	if ledger.generation != before || ledger.sent != nil || ledger.reported {
		t.Fatalf("a probe changed the context ledger: generation %d, sent %v, reported %v", ledger.generation, ledger.sent, ledger.reported)
	}
}
