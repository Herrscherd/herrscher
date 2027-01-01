package host

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSeedTurnIsExportedAsASpan(t *testing.T) {
	collector, exporter := startTelemetryCollector(t)
	newBackend := func(context.Context, state.Session) (backend.Backend, error) {
		return seedBackend{reply: "fait"}, nil
	}
	sess := state.Session{Person: authz.LocalPersonID, Name: "solo", ChannelID: "channel"}
	runtime := oneShotSeedRuntime{
		asked:    seedDesk(t),
		persists: newPersistWrites(),
		messages: clitext.NewMessages(),
		backend:  newBackend,
		sessions: newSessionTable(tableNeeds{messages: clitext.NewMessages(), telemetry: exporter}),
	}
	if _, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", turn.NewID(), nil, runtime); err != nil {
		t.Fatalf("runOneShotSeedWithIDRuntime: %v", err)
	}
	flushTelemetry(t, exporter)
	collector.named(t, "invoke_agent solo")
}
