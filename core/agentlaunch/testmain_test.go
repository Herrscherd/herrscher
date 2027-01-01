package agentlaunch

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func TestMain(m *testing.M) {
	backendfixture.Declare(&plugin.Default)
	os.Exit(m.Run())
}

type stubBackend struct{}

func (stubBackend) Respond(context.Context, contracts.Prompt, func(backend.Event)) (string, error) {
	return "", nil
}

func (stubBackend) Close() error { return nil }

func listedModels(t *testing.T, plugins []plugin.Plugin) *modelcatalog.Discovery {
	t.Helper()
	models := ModelDiscoveryAt(clitext.NewMessages(), filepath.Join(t.TempDir(), "state.json"))
	for idx := range plugins {
		if plugins[idx].Discover == nil {
			continue
		}
		outcomes, err := models.RefreshVendor(t.Context(), plugins, plugins[idx].Manifest.Kind)
		if err != nil || len(outcomes) != 1 || !outcomes[0].Refreshed {
			t.Fatalf("list the models of %s: outcomes = %+v, err = %v", plugins[idx].Manifest.Kind, outcomes, err)
		}
	}
	return models
}
