package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestOneShotSeedForgetsItsApprovalDriverOnReturn(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	backend := func(context.Context, state.Session) (contracts.Backend, error) {
		return seedBackend{reply: "réponse"}, nil
	}
	sess := state.Session{Person: state.LocalPersonID, Name: "solo", ChannelID: "channel"}
	runtime := oneShotSeedRuntime{desk: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), cliMessages: clitext.NewMessages(), backend: backend, sessions: sessions}

	if _, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", newTurnID(), nil, runtime); err != nil {
		t.Fatalf("runOneShotSeedWithIDRuntime: %v", err)
	}
	if driver := sessions.approvalDriver(sess.Name); driver != nil {
		t.Fatal("the one-shot left its approval driver observed after it returned")
	}
}
