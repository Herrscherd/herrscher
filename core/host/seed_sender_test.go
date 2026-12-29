package host

import (
	"context"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

func TestASeedRunBySessionCarriesThatSessionAsSender(t *testing.T) {
	sess := state.Session{Person: authz.LocalPersonID, Name: "solo", ChannelID: "channel"}
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead"))
	if from := seedHumanFrom(ctx, t, sess); from != "lead" {
		t.Fatalf("seed run by session lead: human event from = %q, want lead", from)
	}
}

func TestASeedRunByTheOperatorCarriesNoSender(t *testing.T) {
	sess := state.Session{Person: authz.LocalPersonID, Name: "solo", ChannelID: "channel"}
	ctx := WithLocalOperator(context.Background())
	if from := seedHumanFrom(ctx, t, sess); from != "" {
		t.Fatalf("seed run by the operator: human event from = %q, want none", from)
	}
}

func seedHumanFrom(ctx context.Context, t *testing.T, sess state.Session) string {
	t.Helper()
	var mu sync.Mutex
	var events []contracts.Event
	runtime := oneShotSeedRuntime{
		asked:    seedDesk(t),
		persists: newPersistWrites(),
		messages: clitext.NewMessages(),
		backend: func(context.Context, state.Session) (backend.Backend, error) {
			return seedBackend{reply: "réponse"}, nil
		},
		publish: func(_ string, event contracts.Event) {
			mu.Lock()
			defer mu.Unlock()
			events = append(events, event)
		},
	}
	if _, err := runOneShotSeedWithIDRuntime(ctx, sess, "tâche", turn.NewID(), nil, runtime); err != nil {
		t.Fatalf("runOneShotSeedWith: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	for idx := range events {
		if events[idx].Body.Type() == contracts.EventHuman {
			return eventview.Of(events[idx]).From
		}
	}
	t.Fatalf("no human event among %+v", events)
	return ""
}
