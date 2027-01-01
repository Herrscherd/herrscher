package bridge

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
)

func TestEmitBackendEventForwardsTheResetAsTheResetEvent(t *testing.T) {
	var sink recordSink
	emitBackendEvent(&sink, backend.Event{Kind: backendKindReset}, 0, 0, 0, 0)
	if len(sink.events) != 1 || sink.events[0].Body.Type() != contracts.EventReset {
		t.Fatalf("a backend reset must reach the TUI as the reset event: %+v", sink.events)
	}
}
