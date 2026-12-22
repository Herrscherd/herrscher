package host

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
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
		models := newModelDiscovery(newHostMessages(), statePath)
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

func TestTheLoopDownloadsThePricesUnlessDiscoveryIsOff(t *testing.T) {
	cases := map[string]struct {
		discover string
		want     int32
	}{
		"on":  {"", 1},
		"off": {noneVendors, 0},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv(envModelsDiscover, test.discover)
			var downloads atomic.Int32
			answered := make(chan struct{}, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				downloads.Add(1)
				w.WriteHeader(http.StatusServiceUnavailable)
				answered <- struct{}{}
			}))
			t.Cleanup(server.Close)
			models := newModelDiscovery(newHostMessages(), filepath.Join(t.TempDir(), "state.json"))
			models.prices.URL, models.prices.Client = server.URL, server.Client()
			stop := models.Start(t.Context(), nil)
			if test.want > 0 {
				<-answered
			}
			stop()
			if got := downloads.Load(); got != test.want {
				t.Fatalf("price downloads = %d, want %d", got, test.want)
			}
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
	models := newModelDiscovery(newHostMessages(), filepath.Join(t.TempDir(), "state.json"))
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
	models := newModelDiscovery(newHostMessages(), filepath.Join(t.TempDir(), "state.json"))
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
