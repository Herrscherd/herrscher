package bridge

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/probewire"
)

func runContextProbe(sink contracts.EventSink, aff affordances, request contracts.Event) {
	sink.Emit(probewire.Answer(request, contracts.Event{T: probewire.EventSizes, Injected: aff.lastTurn.last()}))
}
