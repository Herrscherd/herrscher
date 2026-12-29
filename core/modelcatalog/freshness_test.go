package modelcatalog

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

var errModelsOffline = errors.New("vendor down")

func nativeModel(id string) contracts.ModelSpec {
	return contracts.ModelSpec{ID: id, Label: id, Arg: id, Route: contracts.RouteNative}
}

func offeredIDs(models *Discovery, plugins []plugin.Plugin) []string {
	entries := Offered(plugins, contracts.PolicyAll, models.Sources())
	ids := make([]string, 0, len(entries))
	for idx := range entries {
		ids = append(ids, entries[idx].ID)
	}
	return ids
}

func releasingPlugins(released *atomic.Bool) []plugin.Plugin {
	return discoveringPlugins(func(context.Context, plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		if released.Load() {
			return []contracts.ModelSpec{nativeModel("a-1"), nativeModel("a-2")}, nil
		}
		return []contracts.ModelSpec{nativeModel("a-1")}, nil
	})
}

func TestAModelReleasedWhileTheDaemonRunsAppearsWithoutARestart(t *testing.T) {
	t.Setenv(envModelsDiscover, "")
	t.Setenv(envModelsTTL, "")
	statePath := filepath.Join(t.TempDir(), "state.json")
	synctest.Test(t, func(t *testing.T) {
		var released atomic.Bool
		plugins := releasingPlugins(&released)
		models := discoveryIn(filepath.Dir(statePath))
		stop := models.Start(t.Context(), plugins)
		defer stop()
		time.Sleep(time.Minute)
		if got := offeredIDs(models, plugins); !slices.Equal(got, []string{"a-1"}) {
			t.Fatalf("models at startup = %v, want a-1", got)
		}
		released.Store(true)
		time.Sleep(defaultModelsTTL + 2*discoveryCheckEvery)
		if got := offeredIDs(models, plugins); !slices.Equal(got, []string{"a-1", "a-2"}) {
			t.Fatalf("models after the release = %v, want a-1 and a-2", got)
		}
	})
}

func TestTheLoopDownloadsThePricesUnlessDiscoveryIsOff(t *testing.T) {
	cases := map[string]struct {
		discover   string
		downloaded bool
	}{
		"on":  {"", true},
		"off": {noneVendors, false},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv(envModelsDiscover, test.discover)
			statePath := filepath.Join(t.TempDir(), "state.json")
			synctest.Test(t, func(t *testing.T) {
				prices := &fakePrices{}
				models := discoveryIn(filepath.Dir(statePath), func(needs *Needs) { needs.Prices = prices })
				stop := models.Start(t.Context(), nil)
				defer stop()
				time.Sleep(discoveryCheckEvery + time.Minute)
				if got := prices.refreshed.Load(); (got > 0) != test.downloaded {
					t.Fatalf("price downloads = %d, want some: %t", got, test.downloaded)
				}
			})
		})
	}
}

func TestEnsureListedAsksOnlyWhenNoModelIsKnown(t *testing.T) {
	t.Setenv(envModelsDiscover, "")
	var asked atomic.Int32
	plugins := discoveringPlugins(func(context.Context, plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		asked.Add(1)
		return []contracts.ModelSpec{nativeModel("a-1")}, nil
	})
	models := discoveryIn(t.TempDir())
	for range 2 {
		if err := models.EnsureListed(t.Context(), plugins); err != nil {
			t.Fatalf("EnsureListed: %v", err)
		}
	}
	if got := asked.Load(); got != 1 {
		t.Fatalf("backend asked %d times, want once", got)
	}
	if got := offeredIDs(models, plugins); !slices.Equal(got, []string{"a-1"}) {
		t.Fatalf("models = %v, want a-1", got)
	}
}

func TestEnsureListedReportsWhyNoModelIsKnown(t *testing.T) {
	t.Setenv(envModelsDiscover, "")
	plugins := discoveringPlugins(func(context.Context, plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		return nil, errModelsOffline
	})
	models := discoveryIn(t.TempDir())
	if err := models.EnsureListed(t.Context(), plugins); !errors.Is(err, errModelsOffline) {
		t.Fatalf("EnsureListed = %v, want errModelsOffline", err)
	}
}

func TestProbeAccessNamesTheCheapestOfferedModelOfTheVendor(t *testing.T) {
	cheapButHidden := nativeModel("a-old")
	cheapButHidden.Hidden = true
	plugins := []plugin.Plugin{
		servingPlugin("alpha", nativeModel("a-big"), nativeModel("a-small"), nativeModel("a-unpriced"), cheapButHidden),
		servingPlugin("beta", nativeModel("b-tiny")),
	}
	models := listedModels(t, plugins, func(needs *Needs) {
		needs.Prices = &fakePrices{listed: listedPrices{
			"a-big":   {Rates: Rates{Input: 5, Output: 25}},
			"a-small": {Rates: Rates{Input: 1, Output: 5}},
			"a-old":   {Rates: Rates{Input: 0.1, Output: 0.1}},
			"b-tiny":  {Rates: Rates{Input: 0.1, Output: 0.1}},
		}}
	})
	access := models.ProbeAccess(plugins, "alpha", contracts.ProbeAccess{})
	if access.CheapestModel != "a-small" || len(access.Models) != 4 {
		t.Fatalf("access = %+v, want a-small among the 4 models of alpha", access)
	}
}

func TestProbeAccessRunsNoNativeModelUnderGatewayOnly(t *testing.T) {
	plugins := []plugin.Plugin{servingPlugin("alpha", nativeModel("a-1"))}
	models := listedModels(t, plugins)
	for policy, want := range map[contracts.RoutePolicy]bool{contracts.PolicyAll: true, contracts.PolicyGatewayOnly: false} {
		t.Run(string(policy), func(t *testing.T) {
			t.Setenv(EnvRoutePolicy, string(policy))
			if got := models.ProbeAccess(plugins, "alpha", contracts.ProbeAccess{Deep: true}).Deep; got != want {
				t.Fatalf("deep check = %t, want %t", got, want)
			}
		})
	}
}

func TestAModelThePolicyExcludesDoesNotReserveItsID(t *testing.T) {
	served := nativeModel("shared")
	throughGateway := nativeModel("shared")
	throughGateway.Route = contracts.RouteGateway
	sources := Sources{discovered: snapshot{Vendors: map[string]vendorDiscovery{
		"alpha": {Models: toCached([]contracts.ModelSpec{served})},
		"beta":  {Models: toCached([]contracts.ModelSpec{throughGateway})},
	}}}
	plugins := []plugin.Plugin{servingPlugin("alpha"), servingPlugin("beta")}
	entries := Offered(plugins, contracts.PolicyGatewayOnly, sources)
	if len(entries) != 1 || entries[0].Vendor != "beta" {
		t.Fatalf("gateway-only catalog = %+v, want the gateway model of beta", entries)
	}
}

func TestAFailedListingIsSharedThenRetried(t *testing.T) {
	t.Setenv(envModelsDiscover, "")
	statePath := filepath.Join(t.TempDir(), "state.json")
	synctest.Test(t, func(t *testing.T) {
		var asked atomic.Int32
		plugins := discoveringPlugins(func(context.Context, plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
			asked.Add(1)
			return nil, errModelsOffline
		})
		models := discoveryIn(filepath.Dir(statePath))
		var callers sync.WaitGroup
		for range 3 {
			callers.Go(func() { models.EnsureListedFor(t.Context(), plugins, "a-1") })
		}
		callers.Wait()
		if got := asked.Load(); got != 1 {
			t.Fatalf("backend asked %d times by three callers, want once", got)
		}
		time.Sleep(unlistedRetryAfter)
		models.EnsureListedFor(t.Context(), plugins, "a-1")
		if got := asked.Load(); got != 2 {
			t.Fatalf("backend asked %d times after the retry delay, want twice", got)
		}
	})
}

func TestACanceledListingDoesNotDelayTheNextOne(t *testing.T) {
	t.Setenv(envModelsDiscover, "")
	plugins := discoveringPlugins(func(ctx context.Context, _ plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		return []contracts.ModelSpec{nativeModel("a-1")}, ctx.Err()
	})
	models := discoveryIn(t.TempDir())
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	models.EnsureListedFor(canceled, plugins, "a-1")
	models.EnsureListedFor(t.Context(), plugins, "a-1")
	if got := offeredIDs(models, plugins); len(got) != 1 {
		t.Fatalf("models after a canceled listing = %v, want a-1", got)
	}
}

func TestACanceledCallerDoesNotWaitForTheListing(t *testing.T) {
	t.Setenv(envModelsDiscover, "")
	statePath := filepath.Join(t.TempDir(), "state.json")
	synctest.Test(t, func(t *testing.T) {
		answer := make(chan struct{})
		plugins := discoveringPlugins(func(context.Context, plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
			<-answer
			return []contracts.ModelSpec{nativeModel("a-1")}, nil
		})
		models := discoveryIn(filepath.Dir(statePath))
		var callers sync.WaitGroup
		callers.Go(func() { models.EnsureListedFor(t.Context(), plugins, "a-1") })
		synctest.Wait()
		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		asked := time.Now()
		models.EnsureListedFor(canceled, plugins, "a-1")
		waited := time.Since(asked)
		close(answer)
		callers.Wait()
		if waited != 0 {
			t.Fatalf("canceled caller waited %s for the listing", waited)
		}
	})
}
