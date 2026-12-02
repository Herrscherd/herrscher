package bridge

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/compactwire"
)

func runCompact(ctx context.Context, sink contracts.EventSink, backend contracts.Backend, ctrl *turnController, approvals *approvalChannel, lang i18n.Language, event contracts.Event) {
	emit := func(frame contracts.Event) {
		sink.Emit(compactwire.Answer(event, frame))
	}
	compactor, ok := compactorOf(backend)
	if !ok {
		emit(compactwire.NoPort())
		return
	}
	req, err := compactwire.DecodeRequest(event)
	if err != nil {
		emit(compactwire.Failure(err))
		return
	}
	turnCtx, endTurn := ctrl.begin(ctx)
	defer endTurn()
	turnCtx = approvals.attach(turnCtx, lang)
	result, err := compactor.Compact(turnCtx, req, func(progress contracts.BackendEvent) {
		if progress.Detail != "" {
			emit(compactwire.Progress(progress.Detail))
		}
	})
	if err != nil {
		emit(compactwire.Failure(err))
		return
	}
	frame, err := compactwire.Result(result)
	if err != nil {
		emit(compactwire.Failure(err))
		return
	}
	emit(frame)
}
