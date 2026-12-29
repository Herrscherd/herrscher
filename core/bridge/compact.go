package bridge

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/compactwire"
)

func runCompact(ctx context.Context, sink contracts.EventSink, backend contracts.Backend, ctrl *turnController, approvals *approvalChannel, lang i18n.Language, request contracts.CompactEvent) {
	emit := func(body contracts.EventBody) {
		sink.Emit(contracts.Event{Body: body})
	}
	compactor, ok := compactorOf(backend)
	if !ok {
		emit(compactwire.NoPort(request.CallID))
		return
	}
	turnCtx, endTurn := ctrl.begin(ctx)
	defer endTurn()
	turnCtx = approvals.attach(turnCtx, lang)
	result, err := compactor.Compact(turnCtx, compactwire.DecodeRequest(request), func(progress contracts.BackendEvent) {
		if progress.Detail != "" {
			emit(compactwire.Progress(request.CallID, progress.Detail))
		}
	})
	if err != nil {
		emit(compactwire.Failure(request.CallID, err))
		return
	}
	emit(compactwire.Result(request.CallID, result))
}
