package host

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

const envModelsDiscover = "HERRSCHER_MODELS_DISCOVER"

func nativeModel(id string) contracts.ModelSpec {
	return contracts.ModelSpec{ID: id, Label: id, Arg: id, Route: contracts.RouteNative}
}

func servingPlugin(kind string, models ...contracts.ModelSpec) plugin.Plugin {
	return plugin.Plugin{
		Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend},
		Discover: func(context.Context, plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) { return models, nil },
	}
}

func fakePlugins() []plugin.Plugin {
	return []plugin.Plugin{
		servingPlugin("alpha", nativeModel("a-native"), contracts.ModelSpec{ID: "a-gw", Label: "A gateway", Arg: "ag", Route: contracts.RouteGateway}),
		servingPlugin("beta", nativeModel("b-native")),
	}
}

func listedModels(t *testing.T, plugins []plugin.Plugin) *modelcatalog.Discovery {
	t.Helper()
	return listedModelsAt(t, filepath.Join(t.TempDir(), "state.json"), plugins)
}

func listedModelsAt(t *testing.T, statePath string, plugins []plugin.Plugin) *modelcatalog.Discovery {
	t.Helper()
	models := agentlaunch.ModelDiscoveryAt(clitext.NewMessages(), statePath)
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

func registerPlugins(t *testing.T, plugins []plugin.Plugin) {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	for idx := range plugins {
		plugin.Default.Register(plugins[idx])
	}
}

func writePrices(t *testing.T, statePath, list string) {
	t.Helper()
	path := agentlaunch.PriceSourceFor(statePath).Path
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}
}
