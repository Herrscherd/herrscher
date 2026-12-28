package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSeedTurnIsExportedAsASpan(t *testing.T) {
	collector, exporter := startTelemetryCollector(t)
	backend := func(context.Context, state.Session) (contracts.Backend, error) {
		return seedBackend{reply: "fait"}, nil
	}
	sess := state.Session{Person: authz.LocalPersonID, Name: "solo", ChannelID: "channel"}
	runtime := oneShotSeedRuntime{
		asked:    seedDesk(t),
		persists: newPersistWrites(),
		messages: clitext.NewMessages(),
		backend:  backend,
		sessions: newSessionTable(tableNeeds{messages: clitext.NewMessages(), telemetry: exporter}),
	}
	if _, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", turn.NewID(), nil, runtime); err != nil {
		t.Fatalf("runOneShotSeedWithIDRuntime: %v", err)
	}
	flushTelemetry(t, exporter)
	collector.named(t, "invoke_agent solo")
}
