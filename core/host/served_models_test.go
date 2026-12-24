package host

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func servingPlugin(kind string, models ...contracts.ModelSpec) contracts.Plugin {
	return contracts.Plugin{
		Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend},
		Discover: liveAnswer(models...),
	}
}

func servedCache(t *testing.T, plugins []contracts.Plugin) discoveryCache {
	t.Helper()
	cache := emptyDiscoveryCache()
	for idx := range plugins {
		if plugins[idx].Discover == nil {
			continue
		}
		models, err := plugins[idx].Discover(t.Context(), contracts.DiscoveryAccess{})
		if err != nil {
			t.Fatalf("discover %s: %v", plugins[idx].Manifest.Kind, err)
		}
		cache.Vendors[plugins[idx].Manifest.Kind] = vendorDiscovery{FetchedAt: time.Now(), Models: toCached(models)}
	}
	return cache
}

func servedSources(t *testing.T, plugins []contracts.Plugin) Sources {
	t.Helper()
	return Sources{discovered: servedCache(t, plugins)}
}

func listedModels(t *testing.T, plugins []contracts.Plugin) *ModelDiscovery {
	t.Helper()
	return listedModelsAt(t, filepath.Join(t.TempDir(), "state.json"), plugins)
}

func listedModelsAt(t *testing.T, statePath string, plugins []contracts.Plugin) *ModelDiscovery {
	t.Helper()
	if err := saveDiscoveryCache(clitext.NewMessages(), discoveryCacheIn(filepath.Dir(statePath)), servedCache(t, plugins)); err != nil {
		t.Fatalf("save the served models: %v", err)
	}
	return newModelDiscovery(clitext.NewMessages(), statePath)
}

func registerPlugins(t *testing.T, plugins []contracts.Plugin) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	for idx := range plugins {
		contracts.Default.Register(plugins[idx])
	}
}

func writePrices(t *testing.T, models *ModelDiscovery, list string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(models.prices.Path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(models.prices.Path, []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}
}
