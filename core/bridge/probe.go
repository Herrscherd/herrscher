package bridge

import (
	"errors"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/probewire"
)

func runContextProbe(sink contracts.EventSink, aff affordances, lang i18n.Language, request contracts.Event) {
	sink.Emit(probewire.Answer(request, contracts.Event{T: probewire.EventSizes, Injected: contextSizes(aff.log, aff, lang)}))
}

func contextSizes(log *slog.Logger, aff affordances, lang i18n.Language) []contracts.InjectedPart {
	if parts := aff.lastTurn.last(); parts != nil {
		return parts
	}
	eng, err := aff.skillState()
	if err != nil && !errors.Is(err, errSkillsOff) {
		log.Warn("context probe sized without the skills", "err", err)
	}
	return composeTurnContext("", eng, aff, "", lang).sizes()
}
