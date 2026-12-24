package host

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type failingSeedBackend struct{}

func (failingSeedBackend) Respond(context.Context, contracts.Prompt, func(contracts.BackendEvent)) (string, error) {
	return "", errors.New("refused by the vendor")
}
func (failingSeedBackend) Close() error { return nil }

func TestTheOneShotBridgeCancelsTheSeedOnlyWhenNoReplyCame(t *testing.T) {
	for _, tc := range []struct {
		name       string
		backend    error
		turn       contracts.Backend
		wantCancel bool
	}{
		{name: "a failed turn still hands its reply back", turn: failingSeedBackend{}, wantCancel: false},
		{name: "a backend that cannot start hands no reply", backend: errors.New("no model"), wantCancel: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cancelled := false
			toBridge := make(chan contracts.Event, 1)
			fromBridge := make(chan contracts.Event, bridgeEventBuffer)
			bridgeErr := make(chan error, 1)
			toBridge <- contracts.Event{T: eventwire.EventInput, Text: "tâche"}
			runtime := oneShotSeedRuntime{desk: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), cliMessages: clitext.NewMessages(), backend: func(context.Context, state.Session) (contracts.Backend, error) {
				return tc.turn, tc.backend
			}}
			runOneShotBridge(context.Background(), func() { cancelled = true }, state.Session{Person: state.LocalPersonID, Name: "solo", ChannelID: "channel"}, nil, runtime, toBridge, fromBridge, bridgeErr)
			if cancelled != tc.wantCancel {
				t.Fatalf("cancelled = %t, want %t", cancelled, tc.wantCancel)
			}
			if err := <-bridgeErr; err == nil {
				t.Fatal("bridge error = nil, want the failure")
			}
		})
	}
}

func TestAFailedOneShotTurnDoesNotConsolidate(t *testing.T) {
	backend := func(context.Context, state.Session) (contracts.Backend, error) {
		return failingSeedBackend{}, nil
	}
	sess := state.Session{Person: state.LocalPersonID, Name: "orchestrator", ChannelID: "channel"}
	orch := &consolidateSpy{}
	_, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "délègue", newTurnID(), orch, oneShotSeedRuntime{desk: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), cliMessages: clitext.NewMessages(), backend: backend})
	if _, failed := errors.AsType[*bridge.TurnFailedError](err); !failed {
		t.Fatalf("seed error = %v, want a failed turn", err)
	}
	if orch.called {
		t.Fatal("a failed turn returned no reply, so consolidating would only call the provider that just failed")
	}
}

func TestAFailedSeedTurnReadsInTheOperatorLanguage(t *testing.T) {
	backend := func(context.Context, state.Session) (contracts.Backend, error) {
		return failingSeedBackend{}, nil
	}
	_, err := runOneShotSeedWithIDRuntime(context.Background(), state.Session{Person: state.LocalPersonID, Name: "solo", ChannelID: "channel"}, "tâche", newTurnID(), nil, oneShotSeedRuntime{desk: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), cliMessages: clitext.NewMessages(), backend: backend, warnings: io.Discard})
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
