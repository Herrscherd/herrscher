package host

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/memorylink"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func TestALocalOneShotSeedKnowsTheListedModels(t *testing.T) {
	t.Setenv(envModelsDiscover, "")
	t.Setenv(modelcatalog.EnvRoutePolicy, "")
	t.Setenv("HERRSCHER_BACKEND", "")
	model := nativeModel("a-1")
	served := servingPlugin("alpha", model)
	served.Backend = func(context.Context, contracts.PluginConfig) (backend.Backend, error) {
		return nil, errBackendReached
	}
	registerPlugins(t, []plugin.Plugin{served})
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	store := state.NewState(statePath)
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", ChannelID: "c1", Vendor: "alpha", ModelID: model.ID}, nil); err != nil {
		t.Fatal(err)
	}
	messages := clitext.NewMessages()
	sessions := newSessionTable(tableNeeds{messages: messages, memories: memorylink.NewLocal(messages)})
	models := agentlaunch.ModelDiscoveryAt(messages, statePath)
	ledger := localUsageLedger(dir, store, messages, io.Discard, slog.New(slog.DiscardHandler))
	desk := oneShotDesk{sessions: sessions, store: store, models: models, ledger: ledger}
	reg := sessionLeafRegistry(t, sessioncmd.Seed(testLeafNames(t), desk.needs()))
	paths := map[string]func() error{
		"seed": func() error {
			_, err := reg.Run(principalCtx(t, authz.LocalPrincipal), []string{nsSession, verbSeed}, command.Input{Args: map[string]string{paramName: "alpha", "task": "hello"}})
			return err
		},
		"handoff brief": func() error {
			_, err := desk.brief(t.Context(), "alpha", "brief")
			return err
		},
	}
	for name, run := range paths {
		t.Run(name, func(t *testing.T) {
			if err := run(); !errors.Is(err, errBackendReached) {
				t.Fatalf("error = %v, want the backend to be built for the listed model", err)
			}
		})
	}
}
