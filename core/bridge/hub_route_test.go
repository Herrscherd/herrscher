package bridge

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
)

type compactingEditingBackend struct {
	editingBackend
}

func (compactingEditingBackend) Compact(context.Context, backend.CompactRequest, func(backend.Event)) (backend.CompactResult, error) {
	return backend.CompactResult{TokensAfter: 7, TokensMeasured: true, Note: "ok"}, nil
}

func TestHubRoutesCompactionAndHistoryFrames(t *testing.T) {
	var pruned []contracts.HistoryEdit
	in := make(chan contracts.Event, 2)
	in <- contracts.Event{Body: compactFrame()}
	in <- contracts.Event{Body: pruneFrame(t, contracts.HistoryEdit{CallID: "c1", Action: contracts.PruneCall})}
	close(in)
	sink := &recordSink{}
	runHubTurnsCtl(context.Background(), in, sink, compactingEditingBackend{editingBackend{pruned: &pruned}}, nil, &turnController{}, affordances{log: testLogger(), messages: testMessages()}, nil)
	var compacted, prunedAnswers int
	for _, event := range sink.events {
		switch event.Body.(type) {
		case contracts.CompactResultEvent:
			compacted++
		case contracts.HistoryPrunedEvent:
			prunedAnswers++
		}
	}
	if compacted != 1 {
		t.Fatalf("events = %+v, want one compaction result from the hub", sink.events)
	}
	if prunedAnswers != 1 || len(pruned) != 1 {
		t.Fatalf("events = %+v, pruned = %+v, want the hub to apply the prune and answer it", sink.events, pruned)
	}
}
