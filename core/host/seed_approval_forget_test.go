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

func TestOneShotSeedForgetsItsApprovalDriverOnReturn(t *testing.T) {
	sessions := idleTable()
	newBackend := func(context.Context, state.Session) (backend.Backend, error) {
		return seedBackend{reply: "réponse"}, nil
	}
	sess := state.Session{Person: authz.LocalPersonID, Name: "solo", ChannelID: "channel"}
	runtime := oneShotSeedRuntime{asked: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), backend: newBackend, sessions: sessions}

	if _, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", turn.NewID(), nil, runtime); err != nil {
		t.Fatalf("runOneShotSeedWithIDRuntime: %v", err)
	}
	if driver := sessions.Asking(sess.Name); driver != nil {
		t.Fatal("the one-shot left its approval driver observed after it returned")
	}
}
