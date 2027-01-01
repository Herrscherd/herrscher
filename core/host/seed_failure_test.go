package host

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type failingSeedBackend struct{}

func (failingSeedBackend) Respond(context.Context, contracts.Prompt, func(backend.Event)) (string, error) {
	return "", errors.New("refused by the vendor")
}
func (failingSeedBackend) Close() error { return nil }

func TestAFailedOneShotTurnDoesNotConsolidate(t *testing.T) {
	newBackend := func(context.Context, state.Session) (backend.Backend, error) {
		return failingSeedBackend{}, nil
	}
	sess := state.Session{Person: authz.LocalPersonID, Name: "orchestrator", ChannelID: "channel"}
	orch := &consolidateSpy{}
	_, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "délègue", turn.NewID(), orch, oneShotSeedRuntime{asked: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), backend: newBackend})
	if _, failed := errors.AsType[*bridge.TurnFailedError](err); !failed {
		t.Fatalf("seed error = %v, want a failed turn", err)
	}
	if orch.called {
		t.Fatal("a failed turn returned no reply, so consolidating would only call the provider that just failed")
	}
}

func TestAFailedSeedTurnReadsInTheOperatorLanguage(t *testing.T) {
	newBackend := func(context.Context, state.Session) (backend.Backend, error) {
		return failingSeedBackend{}, nil
	}
	_, err := runOneShotSeedWithIDRuntime(context.Background(), state.Session{Person: authz.LocalPersonID, Name: "solo", ChannelID: "channel"}, "tâche", turn.NewID(), nil, oneShotSeedRuntime{asked: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), backend: newBackend, warnings: io.Discard})
	for _, tc := range []struct {
		lang i18n.Language
		want string
	}{
		{i18n.English, "unexpected error: refused by the vendor"},
		{i18n.French, "erreur inattendue : refused by the vendor"},
	} {
		if got := cli.Localize(clitext.NewMessages(), err, tc.lang).Error(); !strings.Contains(got, tc.want) {
			t.Errorf("%s: got %q, want it to contain %q", tc.lang, got, tc.want)
		}
	}
}
