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

func TestHostWireEventTypesAreListedInTheProtocol(t *testing.T) {
	listed := []string{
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
	types := append(protocol.EventTypes(), protocol.BridgeEventTypes()...)
	for _, eventType := range listed {
		if !slices.Contains(types, eventType) {
			t.Errorf("event type %q is used by the host wire but missing from protocol.EventTypes and BridgeEventTypes", eventType)
		}
	}
}
