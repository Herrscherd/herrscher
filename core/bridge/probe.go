package bridge

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/probewire"
)

func runContextProbe(ctx context.Context, sink contracts.EventSink, orch contracts.Orchestrator, aff affordances, lang i18n.Language, request contracts.Event) {
	eng, err := aff.skillState()
	if err != nil && !errors.Is(err, errSkillsOff) {
		logger.Warn("context probe sized without the skills", "err", err)
	}
	turn := composeTurnContext(memoryContext(ctx, orch), eng, aff, "", lang)
	sink.Emit(probewire.Answer(request, contracts.Event{T: probewire.EventSizes, Injected: turn.sizes()}))
}
