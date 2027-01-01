package host

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func offers(models *modelcatalog.Discovery, plugins []plugin.Plugin, modelID string) bool {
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
	_ = agentlaunch.ModelDiscoveryAt(clitext.NewMessages(), filepath.Join(t.TempDir(), "state.json"))
	if inherited := os.Getenv("HERRSCHER_STATE_DIR"); inherited != "" {
		t.Fatalf("ModelDiscoveryFor exported HERRSCHER_STATE_DIR=%q to child processes", inherited)
	}
}

func TestModelsListFollowsTheStateFlag(t *testing.T) {
	registerPlugins(t, fakePlugins())
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	statePath := filepath.Join(t.TempDir(), "state.json")
	listedModelsAt(t, statePath, []plugin.Plugin{servingPlugin("alpha", nativeModel("alpha-state-live"))})
	list := mountedLeaf(t, productionRegistry(t), []string{"models", "list"})
	out, err := plain(list.Run(t.Context(), command.Input{Args: map[string]string{"state": statePath}}))
	if err != nil {
		t.Fatalf("models list --state: %v", err)
	}
	if !strings.Contains(out, "alpha-state-live") {
		t.Fatalf("models list --state ignored the state file's cache:\n%s", out)
	}
}

func TestBridgeModelDiscoveryReadsTheCacheBesideItsStateFile(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	listedModelsAt(t, statePath, fakePlugins())
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	if !offers(agentlaunch.ModelDiscoveryAt(clitext.NewMessages(), statePath), fakePlugins(), "a-native") {
		t.Fatal("bridge catalog lacks a-native: it did not read the cache beside --state")
	}
}

func TestAStoredAccountIsAskedForItsModels(t *testing.T) {
	const home = "ALPHA_HOME"
	t.Setenv("HOME", t.TempDir())
	declared := servingPlugin("alpha")
	declared.Declaration = &backend.Declaration{
		Login: backend.LoginDeclaration{Command: []string{"alpha", "login"}, Form: backend.LoginBrowser},
		Home:  backend.HomeDeclaration{Env: home},
	}
	registerPlugins(t, []plugin.Plugin{declared})
	store, err := accounts.Open(clitext.NewMessages(), "")
	if err != nil {
		t.Fatal(err)
	}
	dir, err := store.Create("alpha", "work")
	if err != nil {
		t.Fatal(err)
	}
	declared.Discover = func(_ context.Context, access plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		if access.Getenv(home) != dir {
			return nil, plugin.ErrSignedOut
		}
		return []contracts.ModelSpec{nativeModel("signed-in")}, nil
	}
	plugins := []plugin.Plugin{declared}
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
