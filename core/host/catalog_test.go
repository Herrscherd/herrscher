package host

import (
	"maps"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/usage"
)

func fakePlugins() []contracts.Plugin {
	return []contracts.Plugin{
		servingPlugin(
			"alpha",
			contracts.ModelSpec{ID: "a-native", Label: "A native", Arg: "an", Route: contracts.RouteNative},
			contracts.ModelSpec{ID: "a-gw", Label: "A gateway", Arg: "ag", Route: contracts.RouteGateway},
		),
		servingPlugin("beta", contracts.ModelSpec{ID: "b-native", Label: "B native", Arg: "bn", Route: contracts.RouteNative}),
	}
}

func vendorsByModel(entries []CatalogEntry) map[string]string {
	vendors := make(map[string]string, len(entries))
	for idx := range entries {
		vendors[entries[idx].ID] = entries[idx].Vendor
	}
	return vendors
}

func TestCatalogTagsEachServedModelWithItsBackend(t *testing.T) {
	plugins := fakePlugins()
	got := vendorsByModel(Catalog(plugins, contracts.PolicyAll, servedSources(t, plugins)))
	want := map[string]string{"a-native": "alpha", "a-gw": "alpha", "b-native": "beta"}
	if !maps.Equal(got, want) {
		t.Fatalf("catalog = %v, want %v", got, want)
	}
}

func TestCatalogIsEmptyUntilABackendAnswers(t *testing.T) {
	if got := Catalog(fakePlugins(), contracts.PolicyAll, Sources{}); len(got) != 0 {
		t.Fatalf("catalog before any answer = %+v, want none: no model is written in the code", got)
	}
}

func TestCatalogGatewayOnlyDropsNative(t *testing.T) {
	plugins := fakePlugins()
	got := vendorsByModel(Catalog(plugins, contracts.PolicyGatewayOnly, servedSources(t, plugins)))
	if !maps.Equal(got, map[string]string{"a-gw": "alpha"}) {
		t.Fatalf("gateway-only catalog = %v, want only a-gw", got)
	}
}

func TestCatalogGivesASharedIDToTheFirstRegisteredBackend(t *testing.T) {
	plugins := append(fakePlugins(), servingPlugin(
		"gamma",
		contracts.ModelSpec{ID: "a-native", Label: "clash", Arg: "x", Route: contracts.RouteNative},
		contracts.ModelSpec{ID: "c-native", Label: "C native", Arg: "cn", Route: contracts.RouteNative},
	))
	entries := Catalog(plugins, contracts.PolicyAll, servedSources(t, plugins))
	got := vendorsByModel(entries)
	if got["a-native"] != "alpha" || got["c-native"] != "gamma" || len(entries) != 4 {
		t.Fatalf("catalog = %v, want a-native once on alpha and c-native kept on gamma", got)
	}
}

func TestCatalogDiscardsOnlyTheInvalidListOfABackend(t *testing.T) {
	plugins := append(fakePlugins(), servingPlugin("broken", contracts.ModelSpec{Label: "x", Arg: "x", Route: contracts.RouteNative}))
	got := vendorsByModel(Catalog(plugins, contracts.PolicyAll, servedSources(t, plugins)))
	want := map[string]string{"a-native": "alpha", "a-gw": "alpha", "b-native": "beta"}
	if !maps.Equal(got, want) {
		t.Fatalf("catalog = %v, want %v without the broken backend", got, want)
	}
}

func TestCatalogReadsWindowAndPricesFromThePriceList(t *testing.T) {
	plugins := []contracts.Plugin{servingPlugin(
		"alpha",
		contracts.ModelSpec{ID: "a-native", Label: "A native", Arg: "an", Route: contracts.RouteNative},
		contracts.ModelSpec{ID: "a-sized", Label: "A sized", Arg: "as", Route: contracts.RouteNative, ContextWindow: 300_000},
		contracts.ModelSpec{ID: "a-gw", Label: "A gateway", Arg: "an", Route: contracts.RouteGateway},
	)}
	sources := servedSources(t, plugins)
	sources.prices = priceBook(t, `{"an":{"input_cost_per_token":0.000005,"output_cost_per_token":0.000025,"max_input_tokens":900000},"as":{"max_input_tokens":900000}}`)
	entries := make(map[string]CatalogEntry)
	for _, entry := range Catalog(plugins, contracts.PolicyAll, sources) {
		entries[entry.ID] = entry
	}
	if got := entries["a-native"]; got.ContextWindow != 900_000 || got.rates.input != 5 || got.rates.output != 25 {
		t.Fatalf("a-native = %+v, want the listed 900000 window at 5 and 25", got)
	}
	if got := entries["a-sized"].ContextWindow; got != 300_000 {
		t.Fatalf("a-sized window = %d, want the 300000 its backend answered", got)
	}
	if got := entries["a-gw"]; got.ContextWindow != 900_000 || got.rates.input != 0 {
		t.Fatalf("a-gw = %+v, want the listed window and no price", got)
	}
}

func priceBook(t *testing.T, list string) usage.PriceBook {
	t.Helper()
	book, err := usage.ParsePrices([]byte(list))
	if err != nil {
		t.Fatalf("ParsePrices: %v", err)
	}
	return book
}

func TestLookupModelFindsAndTags(t *testing.T) {
	plugins := fakePlugins()
	e, err := LookupModel(plugins, contracts.PolicyAll, servedSources(t, plugins), "a-gw")
	if err != nil {
		t.Fatalf("LookupModel: %v", err)
	}
	if e.Vendor != "alpha" || e.Route != contracts.RouteGateway {
		t.Fatalf("LookupModel = %+v", e)
	}
}

func TestLookupModelRespectsPolicy(t *testing.T) {
	plugins := fakePlugins()
	if _, err := LookupModel(plugins, contracts.PolicyGatewayOnly, servedSources(t, plugins), "a-native"); err == nil {
		t.Fatal("LookupModel resolved a native model under gateway-only")
	}
}

func TestLookupModelUnknownIsAnError(t *testing.T) {
	plugins := fakePlugins()
	if _, err := LookupModel(plugins, contracts.PolicyAll, servedSources(t, plugins), "nope"); err == nil {
		t.Fatal("LookupModel resolved an unknown model ID")
	}
}

func TestResolvePolicyDefaultsToAll(t *testing.T) {
	got := ResolvePolicy(func(string) string { return "" })
	if got != contracts.PolicyAll {
		t.Fatalf("ResolvePolicy with no env = %q, want PolicyAll", got)
	}
}

func TestResolvePolicyReadsEnv(t *testing.T) {
	got := ResolvePolicy(func(k string) string {
		if k == "HERRSCHER_ROUTE_POLICY" {
			return "gateway-only"
		}
		return ""
	})
	if got != contracts.PolicyGatewayOnly {
		t.Fatalf("ResolvePolicy = %q, want gateway-only", got)
	}
}

func TestResolvePolicyIgnoresGarbage(t *testing.T) {
	got := ResolvePolicy(func(string) string { return "banana" })
	if got != contracts.PolicyAll {
		t.Fatalf("ResolvePolicy(garbage) = %q, want PolicyAll", got)
	}
}

func TestVendorDefaultModelEnvNamesTheVendor(t *testing.T) {
	if got := VendorDefaultModelEnv("banyan"); got != "HERRSCHER_DEFAULT_MODEL_BANYAN" {
		t.Fatalf("banyan: %q", got)
	}
	if got := VendorDefaultModelEnv("my-vendor"); got != "HERRSCHER_DEFAULT_MODEL_MY_VENDOR" {
		t.Fatalf("my-vendor: %q", got)
	}
}
