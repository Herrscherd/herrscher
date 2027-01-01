package bridge

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/historywire"
)

func runHistoryRead(ctx context.Context, sink gateway.EventSink, engine backend.Backend, ctrl *turnController, request contracts.HistoryReadEvent) {
	editor, ok := historyEditorOf(engine)
	if !ok {
		sink.Emit(contracts.Event{Body: historywire.NoPort(request.CallID)})
		return
	}
	readCtx, endRead := ctrl.begin(ctx)
	defer endRead()
	history, err := editor.ReadHistory(readCtx)
	if err != nil {
		sink.Emit(contracts.Event{Body: historywire.Failure(request.CallID, err)})
		return
	}
	frames, err := historywire.History(request.CallID, history)
	if err != nil {
		sink.Emit(contracts.Event{Body: historywire.Failure(request.CallID, err)})
		return
	}
	for i := range frames {
		sink.Emit(contracts.Event{Body: frames[i]})
	}
}

func runHistoryPrune(ctx context.Context, sink gateway.EventSink, engine backend.Backend, ctrl *turnController, request contracts.HistoryPruneEvent) {
	editor, ok := historyEditorOf(engine)
	if !ok {
		sink.Emit(contracts.Event{Body: historywire.NoPort(request.CallID)})
		return
	}
	edits, err := historywire.DecodePrune(request)
	if err != nil {
		sink.Emit(contracts.Event{Body: historywire.Failure(request.CallID, err)})
		return
	}
	if err = contracts.ValidateHistoryEdits(edits); err != nil {
		sink.Emit(contracts.Event{Body: historywire.Failure(request.CallID, err)})
		return
	}
	pruneCtx, endPrune := ctrl.begin(ctx)
	defer endPrune()
	outcome, err := editor.PruneHistory(pruneCtx, edits)
	if err != nil {
		sink.Emit(contracts.Event{Body: historywire.Failure(request.CallID, err)})
		return
	}
	frame, err := historywire.Pruned(request.CallID, outcome)
	if err != nil {
		sink.Emit(contracts.Event{Body: historywire.Failure(request.CallID, err)})
		return
	}
	sink.Emit(contracts.Event{Body: frame})
}
