package bridge

import (
	"errors"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func runContextProbe(sink gateway.EventSink, aff affordances, lang i18n.Language, probe contracts.ContextProbeEvent) {
	sink.Emit(contracts.Event{Body: contracts.ContextSizesEvent{CallID: probe.CallID, Injected: contextSizes(aff.log, aff, lang)}})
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
