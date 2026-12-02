package bridge

import (
	"context"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/probewire"
)

func TestContextProbeSizesWhatTheNextTurnWouldSend(t *testing.T) {
	aff := affordances{caps: "the verbs of this daemon"}
	sink := &recordSink{}
	runContextProbe(context.Background(), sink, stubMemory{recall: "remembered fact"}, aff, i18n.English, probewire.Probe("c7"))
	got := sink.events[len(sink.events)-1]
	want := composeTurnContext("remembered fact", nil, aff, "", i18n.English).sizes()
	if got.T != probewire.EventSizes || got.Who != "c7" || !slices.Equal(got.Injected, want) {
		t.Fatalf("probe answer = %+v, want sizes %+v for call c7", got, want)
	}
}

func TestContextProbeLeavesTheLedgerAlone(t *testing.T) {
	ledger := newContextLedger(true)
	before := ledger.generation
	runContextProbe(context.Background(), &recordSink{}, stubMemory{}, affordances{ledger: ledger}, i18n.English, probewire.Probe("c1"))
	if ledger.generation != before || ledger.sent != nil || ledger.reported {
		t.Fatalf("a probe changed the context ledger: generation %d, sent %v, reported %v", ledger.generation, ledger.sent, ledger.reported)
	}
}

func TestRouterAnswersAContextProbeWithoutRunningTheBackend(t *testing.T) {
	backend := &captureBackend{reply: "ok"}
	sink := &recordSink{}
	router := turnRouter{sink: sink, backend: backend, orch: stubMemory{}, aff: affordances{caps: "the verbs"}}
	if err := router.route(context.Background(), probewire.Probe("c9"), i18n.Language(0)); err != nil {
		t.Fatalf("probe route: %v", err)
	}
	if len(sink.events) != 1 || sink.events[0].T != probewire.EventSizes || sink.events[0].Who != "c9" {
		t.Fatalf("router emitted %+v, want one sizes answer for c9", sink.events)
	}
	if len(backend.texts) != 0 {
		t.Fatalf("a probe ran the backend on %v", backend.texts)
	}
}
