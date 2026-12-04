package eventwire_test

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/outbox"
)

func TestEveryEventTypeTheCodeEmitsIsInTheProtocol(t *testing.T) {
	emitted := []string{
		eventwire.EventMenu,
		eventwire.EventApprovalAnswered,
		eventwire.EventCompactionDone,
		eventwire.EventCompactionFailed,
		eventwire.EventCompactNow,
		compactwire.EventRequest,
		compactwire.EventProgress,
		compactwire.EventResult,
		compactwire.EventError,
		historywire.EventRead,
		historywire.EventHistory,
		historywire.EventPrune,
		historywire.EventPruned,
		historywire.EventError,
		outbox.EventFiles,
	}
	types := protocol.EventTypes()
	for _, eventType := range emitted {
		if !slices.Contains(types, eventType) {
			t.Errorf("event type %q is emitted but missing from protocol.EventTypes", eventType)
		}
	}
}
