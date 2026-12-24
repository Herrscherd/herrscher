package host

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func offers(models *modelcatalog.Discovery, plugins []contracts.Plugin, modelID string) bool {
	entries := modelcatalog.Offered(plugins, contracts.PolicyAll, models.Sources())
	return slices.ContainsFunc(entries, func(entry modelcatalog.Entry) bool { return entry.ID == modelID })
}

func TestTheModelCacheSitsBesideTheDaemonState(t *testing.T) {
	t.Setenv("HERRSCHER_STATE_DIR", "")
	statePath := filepath.Join(t.TempDir(), "elsewhere", "state.json")
	listedModelsAt(t, statePath, fakePlugins())
	if _, err := os.Stat(filepath.Join(filepath.Dir(statePath), modelcatalog.CacheName)); err != nil {
		t.Fatalf("no model cache beside the --state file: %v", err)
	}
}

func TestModelDiscoveryForLeavesTheEnvironmentAlone(t *testing.T) {
	t.Setenv("HERRSCHER_STATE_DIR", "")
	_ = modelDiscoveryAt(clitext.NewMessages(), filepath.Join(t.TempDir(), "state.json"))
	if inherited := os.Getenv("HERRSCHER_STATE_DIR"); inherited != "" {
		t.Fatalf("ModelDiscoveryFor exported HERRSCHER_STATE_DIR=%q to child processes", inherited)
	}
}

func TestModelsListFollowsTheStateFlag(t *testing.T) {
	registerPlugins(t, fakePlugins())
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	statePath := filepath.Join(t.TempDir(), "state.json")
	listedModelsAt(t, statePath, []contracts.Plugin{servingPlugin("alpha", nativeModel("alpha-state-live"))})
	list := mountedLeaf(t, productionRegistry(t), []string{"models", "list"})
	out, err := plain(list.Run(t.Context(), contracts.Input{Args: map[string]string{"state": statePath}}))
	if err != nil {
		t.Fatalf("models list --state: %v", err)
	}
	if !strings.Contains(out, "alpha-state-live") {
		t.Fatalf("models list --state ignored the state file's cache:\n%s", out)
	}
}

func TestChooseVendorHonoursAHiddenRoutePolicy(t *testing.T) {
	models := listedModels(t, fakePlugins())
	if _, _, err := chooseVendor("", "", "a-native", fakePlugins(), models); err != nil {
		t.Fatalf("a-native does not resolve without a policy, the test proves nothing: %v", err)
	}
	t.Setenv(modelcatalog.EnvRoutePolicy, string(contracts.PolicyGatewayOnly))
	restore := envx.Hide([]string{modelcatalog.EnvRoutePolicy})
	defer restore()
	if _, _, err := chooseVendor("", "", "a-native", fakePlugins(), models); err == nil {
		t.Fatal("a native model resolved under a gateway-only policy that is only hidden from the process environment")
	}
}

func TestBridgeModelDiscoveryReadsTheCacheBesideItsStateFile(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	listedModelsAt(t, statePath, fakePlugins())
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	if !offers(BridgeModelDiscovery(clitext.NewMessages(), statePath), fakePlugins(), "a-native") {
		t.Fatal("bridge catalog lacks a-native: it did not read the cache beside --state")
	}
}

func TestAStoredAccountIsAskedForItsModels(t *testing.T) {
	const home = "ALPHA_HOME"
	t.Setenv("HOME", t.TempDir())
	plugin := servingPlugin("alpha")
	plugin.Declaration = &contracts.BackendDeclaration{
		Login: contracts.LoginDeclaration{Command: []string{"alpha", "login"}, Form: contracts.LoginBrowser},
		Home:  contracts.HomeDeclaration{Env: home},
	}
	registerPlugins(t, []contracts.Plugin{plugin})
	store, err := accountStore(clitext.NewMessages(), BackendRequest{})
	if err != nil {
		t.Fatal(err)
	}
	dir, err := store.Create("alpha", "work")
	if err != nil {
		t.Fatal(err)
	}
	plugin.Discover = func(_ context.Context, access contracts.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		if access.Getenv(home) != dir {
			return nil, contracts.ErrSignedOut
		}
		return []contracts.ModelSpec{nativeModel("signed-in")}, nil
	}
	plugins := []contracts.Plugin{plugin}
	if models := listedModels(t, plugins); !offers(models, plugins, "signed-in") {
		t.Fatal("the models of the stored account are not offered")
	}
}

func TestListedPricesReachTheCatalogPerMillionTokens(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	models := listedModelsAt(t, statePath, switchingPlugins())
	writePrices(t, statePath, switchingPrices)
	entry, err := modelcatalog.Lookup(switchingPlugins(), contracts.PolicyAll, models.Sources(), "big")
	if err != nil {
		t.Fatal(err)
	}
	if want := (modelcatalog.Rates{Input: 5, Output: 25, CacheRead: 5, CacheWrite: 5}); entry.Rates != want {
		t.Errorf("rates = %+v, want %+v per million tokens", entry.Rates, want)
	}
	if entry.ContextWindow != 1_050_000 {
		t.Errorf("window = %d, want the listed 1050000", entry.ContextWindow)
	}
}
