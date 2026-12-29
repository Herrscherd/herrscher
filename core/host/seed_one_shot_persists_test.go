package host

import (
	"context"
	"io"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestTheOneShotSeedRunsWithoutASessionTable(t *testing.T) {
	newBackend := func(context.Context, state.Session) (backend.Backend, error) {
		return seedBackend{reply: "réponse sans table"}, nil
	}
	sess := state.Session{Person: authz.LocalPersonID, Name: "solo", ChannelID: "channel"}
	got, err := runOneShotSeedWithIDRuntime(t.Context(), sess, "tâche", turn.NewID(), &consolidateSpy{}, oneShotSeedRuntime{asked: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), backend: newBackend, warnings: io.Discard})
	if err != nil {
		t.Fatalf("seed error = %v, want the reply", err)
	}
	if got != "réponse sans table" {
		t.Fatalf("reply = %q, want %q", got, "réponse sans table")
	}
}
