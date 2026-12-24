package host

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

var errModelsOffline = errors.New("vendor down")

func nativeModel(id string) contracts.ModelSpec {
	return contracts.ModelSpec{ID: id, Label: id, Arg: id, Route: contracts.RouteNative}
}

func offeredIDs(models *ModelDiscovery, plugins []contracts.Plugin) []string {
	entries := Catalog(plugins, contracts.PolicyAll, models.Sources())
	ids := make([]string, 0, len(entries))
	for idx := range entries {
		ids = append(ids, entries[idx].ID)
	}
	return ids
}

func releasingPlugins(released *atomic.Bool) []contracts.Plugin {
	return discoveringPlugins(func(context.Context, contracts.DiscoveryAccess) ([]contracts.ModelSpec, error) {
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
		models := newModelDiscovery(clitext.NewMessages(), statePath)
		models.prices.Client = &http.Client{Transport: refusingTransport{}}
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

type refusingTransport struct{}

func (refusingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errModelsOffline
}

type countingTransport struct{ requests atomic.Int32 }

func (c *countingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	c.requests.Add(1)
	return nil, errModelsOffline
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
				transport := &countingTransport{}
				models := newModelDiscovery(clitext.NewMessages(), statePath)
				models.prices.Client = &http.Client{Transport: transport}
				stop := models.Start(t.Context(), nil)
				defer stop()
				time.Sleep(discoveryCheckEvery + time.Minute)
				if got := transport.requests.Load(); (got > 0) != test.downloaded {
					t.Fatalf("price downloads = %d, want some: %t", got, test.downloaded)
				}
			})
		})
	}
}

func TestEnsureListedAsksOnlyWhenNoModelIsKnown(t *testing.T) {
	t.Setenv(envModelsDiscover, "")
	var asked atomic.Int32
	plugins := discoveringPlugins(func(context.Context, contracts.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		asked.Add(1)
		return []contracts.ModelSpec{nativeModel("a-1")}, nil
	})
	models := newModelDiscovery(clitext.NewMessages(), filepath.Join(t.TempDir(), "state.json"))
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
	plugins := discoveringPlugins(func(context.Context, contracts.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		return nil, errModelsOffline
	})
	models := newModelDiscovery(clitext.NewMessages(), filepath.Join(t.TempDir(), "state.json"))
	if err := models.EnsureListed(t.Context(), plugins); !errors.Is(err, errModelsOffline) {
		t.Fatalf("EnsureListed = %v, want errModelsOffline", err)
	}
}

func TestProbeAccessNamesTheCheapestOfferedModelOfTheVendor(t *testing.T) {
	cheapButHidden := nativeModel("a-old")
	cheapButHidden.Hidden = true
	plugins := []contracts.Plugin{
		servingPlugin("alpha", nativeModel("a-big"), nativeModel("a-small"), nativeModel("a-unpriced"), cheapButHidden),
		servingPlugin("beta", nativeModel("b-tiny")),
	}
	registerPlugins(t, plugins)
	models := listedModels(t, plugins)
	writePrices(t, models, `{
		"a-big": {"input_cost_per_token": 0.000005, "output_cost_per_token": 0.000025},
		"a-small": {"input_cost_per_token": 0.000001, "output_cost_per_token": 0.000005},
		"a-old": {"input_cost_per_token": 0.0000001, "output_cost_per_token": 0.0000001},
		"b-tiny": {"input_cost_per_token": 0.0000001, "output_cost_per_token": 0.0000001}
	}`)
	access := models.probeAccess("alpha", contracts.ProbeAccess{})
	if access.CheapestModel != "a-small" || len(access.Models) != 4 {
		t.Fatalf("access = %+v, want a-small among the 4 models of alpha", access)
	}
}

func TestProbeAccessRunsNoNativeModelUnderGatewayOnly(t *testing.T) {
	plugins := []contracts.Plugin{servingPlugin("alpha", nativeModel("a-1"))}
	registerPlugins(t, plugins)
	models := listedModels(t, plugins)
	for policy, want := range map[contracts.RoutePolicy]bool{contracts.PolicyAll: true, contracts.PolicyGatewayOnly: false} {
		t.Run(string(policy), func(t *testing.T) {
			t.Setenv(EnvRoutePolicy, string(policy))
			if got := models.probeAccess("alpha", contracts.ProbeAccess{Deep: true}).Deep; got != want {
				t.Fatalf("deep check = %t, want %t", got, want)
			}
		})
	}
}

func TestAModelThePolicyExcludesDoesNotReserveItsID(t *testing.T) {
	served := nativeModel("shared")
	throughGateway := nativeModel("shared")
	throughGateway.Route = contracts.RouteGateway
	sources := Sources{discovered: discoveryCache{Vendors: map[string]vendorDiscovery{
		"alpha": {Models: toCached([]contracts.ModelSpec{served})},
		"beta":  {Models: toCached([]contracts.ModelSpec{throughGateway})},
	}}}
	plugins := []contracts.Plugin{servingPlugin("alpha"), servingPlugin("beta")}
	entries := Catalog(plugins, contracts.PolicyGatewayOnly, sources)
	if len(entries) != 1 || entries[0].Vendor != "beta" {
		t.Fatalf("gateway-only catalog = %+v, want the gateway model of beta", entries)
	}
}
