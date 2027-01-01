package modelcatalog

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
)

var errVendorDown = errors.New("vendor down")

func discoveringPlugins(discover plugin.ModelDiscoverer) []plugin.Plugin {
	return []plugin.Plugin{{
		Manifest: contracts.Manifest{Kind: "alpha", Category: contracts.CategoryBackend},
		Discover: discover,
	}}
}

func liveAnswer(models ...contracts.ModelSpec) plugin.ModelDiscoverer {
	return func(context.Context, plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		return models, nil
	}
}

func cacheWith(fetchedAt time.Time, models ...cachedModel) snapshot {
	return snapshot{Vendors: map[string]vendorDiscovery{"alpha": {FetchedAt: fetchedAt, Models: models}}}
}

func TestDiscoveredModelPassesItsArgThrough(t *testing.T) {
	cache := cacheWith(time.Now(), cachedModel{ID: "a-live", Label: "A live", Arg: "live-arg", Route: "native"})
	entry, err := Lookup(fakePlugins(), contracts.PolicyAll, Sources{discovered: cache}, "a-live")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if entry.Arg != "live-arg" {
		t.Fatalf("Arg = %q, want live-arg", entry.Arg)
	}
}

func TestHiddenModelIsDroppedFromCatalog(t *testing.T) {
	sources := servedSources(t, fakePlugins())
	sources.hidden = map[string]bool{"a-native": true}
	got := vendorsByModel(Offered(fakePlugins(), contracts.PolicyAll, sources))
	if !maps.Equal(got, map[string]string{"a-gw": "alpha", "b-native": "beta"}) {
		t.Fatalf("catalog = %v, want every served model but the hidden a-native", got)
	}
}

func TestPersistedModelGoneAtResumeIsNotFound(t *testing.T) {
	cache := cacheWith(time.Now(), cachedModel{ID: "a-gone", Label: "gone", Arg: "gone", Route: "native"})
	if _, err := Lookup(fakePlugins(), contracts.PolicyAll, Sources{}, "a-gone"); err == nil {
		t.Fatal("Lookup found a-gone without a cache entry")
	}
	if _, err := Lookup(fakePlugins(), contracts.PolicyAll, Sources{discovered: cache}, "a-gone"); err != nil {
		t.Fatalf("Lookup lost a-gone with its cache entry: %v", err)
	}
}

func TestFreshCacheIsNotRefreshedWithoutForce(t *testing.T) {
	called := false
	plugins := discoveringPlugins(func(context.Context, plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		called = true
		return nil, nil
	})
	settings := discoverySettings{ttl: time.Hour, timeout: time.Second}
	cache := cacheWith(time.Now(), cachedModel{ID: "a-live", Label: "A live", Arg: "live", Route: "native"})
	_, outcomes := discoveryIn(t.TempDir()).askStale(context.Background(), plugins, cache, settings, time.Now(), false)
	if called || len(outcomes) != 0 {
		t.Fatalf("fresh cache refreshed: called=%v outcomes=%+v", called, outcomes)
	}
}

func TestExpiredCacheIsRefreshed(t *testing.T) {
	plugins := discoveringPlugins(liveAnswer(contracts.ModelSpec{ID: "a-new", Label: "A new", Arg: "new", Route: contracts.RouteNative}))
	settings := discoverySettings{ttl: time.Hour, timeout: time.Second}
	now := time.Now()
	cache := cacheWith(now.Add(-2*time.Hour), cachedModel{ID: "a-old", Label: "A old", Arg: "old", Route: "native"})
	next, outcomes := discoveryIn(t.TempDir()).askStale(context.Background(), plugins, cache, settings, now, false)
	if len(outcomes) != 1 || !outcomes[0].Refreshed {
		t.Fatalf("expired cache not refreshed: %+v", outcomes)
	}
	models := next.modelsOf("alpha")
	if len(models) != 2 || models[0].ID != "a-new" || models[0].Hidden {
		t.Fatalf("cache after refresh = %+v, want a-new offered first", models)
	}
	if models[1].ID != "a-old" || !models[1].Hidden {
		t.Fatalf("withdrawn model = %+v, want a-old kept hidden so its sessions still resume", models[1])
	}
	if outcomes[0].Count != 1 {
		t.Fatalf("outcome count = %d, want 1: a withdrawn model is not offered", outcomes[0].Count)
	}
}

func TestFailedDiscoveryKeepsLastKnownList(t *testing.T) {
	plugins := discoveringPlugins(func(context.Context, plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		return nil, errVendorDown
	})
	settings := discoverySettings{ttl: time.Hour, timeout: time.Second}
	cache := cacheWith(time.Now().Add(-2*time.Hour), cachedModel{ID: "a-live", Label: "A live", Arg: "live", Route: "native"})
	next, outcomes := discoveryIn(t.TempDir()).askStale(context.Background(), plugins, cache, settings, time.Now(), false)
	if len(outcomes) != 1 || outcomes[0].Refreshed || !outcomes[0].Kept {
		t.Fatalf("failure outcome = %+v, want kept and not refreshed", outcomes)
	}
	if models := next.modelsOf("alpha"); len(models) != 1 || models[0].ID != "a-live" {
		t.Fatalf("failed discovery dropped the cache: %+v", models)
	}
}

func TestSilentVendorDoesNotBlockPastItsDeadline(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	plugins := discoveringPlugins(func(context.Context, plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		<-release
		return nil, nil
	})
	settings := discoverySettings{ttl: time.Hour, timeout: 10 * time.Millisecond}
	cache := cacheWith(time.Now().Add(-2*time.Hour), cachedModel{ID: "a-live", Label: "A live", Arg: "live", Route: "native"})
	started := time.Now()
	next, outcomes := discoveryIn(t.TempDir()).askStale(context.Background(), plugins, cache, settings, time.Now(), false)
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("silent vendor blocked refresh for %v", elapsed)
	}
	if len(outcomes) != 1 || !outcomes[0].Kept {
		t.Fatalf("silent vendor outcome = %+v, want kept", outcomes)
	}
	if models := next.modelsOf("alpha"); len(models) != 1 {
		t.Fatalf("silent vendor dropped the cache: %+v", models)
	}
}

func TestDiscoverySettingsFromEnvironment(t *testing.T) {
	t.Setenv(envModelsTTL, "2h")
	t.Setenv(envModelsTimeout, "3s")
	t.Setenv(envModelsDiscover, "banyan, cedar")
	settings := resolveDiscoverySettings()
	if settings.ttl != 2*time.Hour || settings.timeout != 3*time.Second {
		t.Fatalf("durations = %v %v", settings.ttl, settings.timeout)
	}
	if !settings.enabled("banyan") || !settings.enabled("cedar") || settings.enabled("cypress") {
		t.Fatalf("vendor filter = %+v", settings.vendors)
	}
}

func TestDiscoveryDefaultsWhenEnvironmentIsEmpty(t *testing.T) {
	t.Setenv(envModelsTTL, "")
	t.Setenv(envModelsTimeout, "")
	t.Setenv(envModelsDiscover, "")
	settings := resolveDiscoverySettings()
	if settings.ttl != defaultModelsTTL || settings.timeout != defaultModelsTimeout {
		t.Fatalf("defaults = %v %v", settings.ttl, settings.timeout)
	}
	if !settings.enabled("anything") {
		t.Fatal("empty HERRSCHER_MODELS_DISCOVER should enable every vendor")
	}
}

func TestNoneDisablesEveryVendor(t *testing.T) {
	t.Setenv(envModelsDiscover, "none")
	settings := resolveDiscoverySettings()
	if settings.enabled("banyan") {
		t.Fatal("HERRSCHER_MODELS_DISCOVER=none still enables banyan")
	}
}

func TestCacheRoundTripsThroughDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "models-discovered.json")
	fetched := time.Date(2026, 11, 4, 9, 0, 0, 0, time.UTC)
	want := cacheWith(fetched, cachedModel{ID: "a-live", Label: "A live", Arg: "live", Efforts: []string{"low", "high"}, Route: "native"})
	if err := saveDiscoveryCache(clitext.NewMessages(), path, want); err != nil {
		t.Fatalf("saveDiscoveryCache: %v", err)
	}
	got, err := loadDiscoveryCache(clitext.NewMessages(), path)
	if err != nil {
		t.Fatalf("loadDiscoveryCache: %v", err)
	}
	entry := got.Vendors["alpha"]
	if !entry.FetchedAt.Equal(fetched) || len(entry.Models) != 1 || entry.Models[0].ID != "a-live" || len(entry.Models[0].Efforts) != 2 {
		t.Fatalf("round trip = %+v", entry)
	}
}

func TestMissingCacheFileLoadsEmpty(t *testing.T) {
	got, err := loadDiscoveryCache(clitext.NewMessages(), filepath.Join(t.TempDir(), "absent.json"))
	if err != nil {
		t.Fatalf("loadDiscoveryCache on a missing file: %v", err)
	}
	if len(got.Vendors) != 0 {
		t.Fatalf("missing cache loaded %+v", got)
	}
}

func TestSourcesReadTheCacheBesideTheStateFile(t *testing.T) {
	dir := t.TempDir()
	cache := cacheWith(
		time.Now(),
		cachedModel{ID: "a-live", Label: "A live", Arg: "live", Route: "native"},
		cachedModel{ID: "a-native", Label: "A native", Arg: "an", Route: "native"},
	)
	if err := saveDiscoveryCache(clitext.NewMessages(), filepath.Join(dir, CacheName), cache); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envModelsHidden, "a-native")
	sources := discoveryIn(dir).Sources()
	got := Offered(fakePlugins(), contracts.PolicyAll, sources)
	ids := make(map[string]bool)
	for _, entry := range got {
		ids[entry.ID] = true
	}
	if !ids["a-live"] || ids["a-native"] {
		t.Fatalf("catalog from state dir = %v, want a-live and no a-native", ids)
	}
}

func TestHiddenModelStillResumes(t *testing.T) {
	sources := servedSources(t, fakePlugins())
	sources.hidden = map[string]bool{"a-native": true}
	if _, err := Lookup(fakePlugins(), contracts.PolicyAll, sources, "a-native"); err != nil {
		t.Fatalf("hidden model a-native no longer resumes: %v", err)
	}
}

func TestFutureFetchedAtIsStale(t *testing.T) {
	plugins := discoveringPlugins(liveAnswer(contracts.ModelSpec{ID: "a-new", Label: "A new", Arg: "new", Route: contracts.RouteNative}))
	settings := discoverySettings{ttl: time.Hour, timeout: time.Second}
	now := time.Now()
	cache := cacheWith(now.Add(time.Hour), cachedModel{ID: "a-old", Label: "A old", Arg: "old", Route: "native"})
	_, outcomes := discoveryIn(t.TempDir()).askStale(context.Background(), plugins, cache, settings, now, false)
	if len(outcomes) != 1 || !outcomes[0].Refreshed {
		t.Fatalf("cache dated in the future was not refreshed: %+v", outcomes)
	}
}

func TestGatewayOnlyNeverCallsNativeDiscovery(t *testing.T) {
	called := false
	plugins := discoveringPlugins(func(context.Context, plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		called = true
		return nil, nil
	})
	settings := discoverySettings{ttl: time.Hour, timeout: time.Second, policy: contracts.PolicyGatewayOnly}
	_, outcomes := discoveryIn(t.TempDir()).askStale(context.Background(), plugins, cacheWith(time.Now().Add(-2*time.Hour)), settings, time.Now(), true)
	if called || len(outcomes) != 0 {
		t.Fatalf("gateway-only policy called native discovery: called=%v outcomes=%+v", called, outcomes)
	}
}

func TestInvalidAnswerKeepsPreviousCache(t *testing.T) {
	plugins := discoveringPlugins(liveAnswer(contracts.ModelSpec{ID: "", Label: "broken", Arg: "broken", Route: contracts.RouteNative}))
	settings := discoverySettings{ttl: time.Hour, timeout: time.Second}
	cache := cacheWith(time.Now().Add(-2*time.Hour), cachedModel{ID: "a-live", Label: "A live", Arg: "live", Route: "native"})
	next, outcomes := discoveryIn(t.TempDir()).askStale(context.Background(), plugins, cache, settings, time.Now(), false)
	if len(outcomes) != 1 || outcomes[0].Refreshed || !outcomes[0].Kept {
		t.Fatalf("invalid answer outcome = %+v, want kept and not refreshed", outcomes)
	}
	if models := next.modelsOf("alpha"); len(models) != 1 || models[0].ID != "a-live" {
		t.Fatalf("invalid answer replaced the cache: %+v", models)
	}
}

func TestPersistRefreshedKeepsVendorsWrittenByOthers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "models-discovered.json")
	now := time.Now()
	onDisk := snapshot{Vendors: map[string]vendorDiscovery{
		"beta": {FetchedAt: now, Models: []cachedModel{{ID: "b-live", Label: "B live", Arg: "live", Route: "native"}}},
	}}
	if err := saveDiscoveryCache(clitext.NewMessages(), path, onDisk); err != nil {
		t.Fatal(err)
	}
	next := snapshot{Vendors: map[string]vendorDiscovery{
		"alpha": {FetchedAt: now, Models: []cachedModel{{ID: "a-new", Label: "A new", Arg: "new", Route: "native"}}},
	}}
	if err := persistRefreshed(t.Context(), clitext.NewMessages(), path, next, []Outcome{{Vendor: "alpha", Refreshed: true}}); err != nil {
		t.Fatalf("persistRefreshed: %v", err)
	}
	got, err := loadDiscoveryCache(clitext.NewMessages(), path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.modelsOf("alpha")) != 1 || len(got.modelsOf("beta")) != 1 {
		t.Fatalf("cache after persist = %+v, want alpha and beta both kept", got.Vendors)
	}
}

func TestGatewayRoutesDroppedWithoutCredentials(t *testing.T) {
	stateDir := t.TempDir()
	cache := cacheWith(
		time.Now(),
		cachedModel{ID: "a-via-gw", Label: "via gw", Arg: "gw", Route: "gateway"},
		cachedModel{ID: "a-live", Label: "A live", Arg: "live", Route: "native"},
	)
	if err := saveDiscoveryCache(clitext.NewMessages(), filepath.Join(stateDir, CacheName), cache); err != nil {
		t.Fatal(err)
	}
	if ids := catalogIDs(discoveryIn(stateDir)); ids["a-via-gw"] || !ids["a-live"] {
		t.Fatalf("without gateway credentials, catalog = %v, want a-live and no a-via-gw", ids)
	}
	if ids := catalogIDs(discoveryIn(stateDir, throughGateway)); !ids["a-via-gw"] {
		t.Fatalf("with gateway credentials, catalog = %v, want a-via-gw", ids)
	}
}

func catalogIDs(models *Discovery) map[string]bool {
	got := Offered(fakePlugins(), contracts.PolicyAll, models.Sources())
	ids := make(map[string]bool)
	for idx := range got {
		ids[got[idx].ID] = true
	}
	return ids
}

func TestDiscoveryAccessCarriesTheHostRoutePolicy(t *testing.T) {
	var seen contracts.RoutePolicy
	plugins := discoveringPlugins(func(_ context.Context, access plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		seen = access.Policy
		return nil, nil
	})
	settings := discoverySettings{ttl: time.Hour, timeout: time.Second, policy: contracts.PolicyGatewayOnly}
	discoveryIn(t.TempDir(), throughGateway).askStale(context.Background(), plugins, cacheWith(time.Now().Add(-2*time.Hour)), settings, time.Now(), true)
	if seen != contracts.PolicyGatewayOnly {
		t.Fatalf("discovery access policy = %q, want the host gateway-only policy", seen)
	}
}

func TestGatewayOnlyDiscoversThroughTheGatewayWhenCredentialsExist(t *testing.T) {
	var viaGateway string
	plugins := discoveringPlugins(func(_ context.Context, access plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		viaGateway = access.Gateway.BaseURL()
		return nil, nil
	})
	settings := discoverySettings{ttl: time.Hour, timeout: time.Second, policy: contracts.PolicyGatewayOnly}
	_, outcomes := discoveryIn(t.TempDir(), throughGateway).askStale(context.Background(), plugins, cacheWith(time.Now().Add(-2*time.Hour)), settings, time.Now(), true)
	if len(outcomes) != 1 || viaGateway != "https://gateway.example" {
		t.Fatalf("gateway-only with credentials: outcomes=%+v gateway=%q, want one discovery through the gateway", outcomes, viaGateway)
	}
}

func TestSaveDiscoveryCacheCreatesItsDirectoryPrivately(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state", "nested")
	if err := saveDiscoveryCache(clitext.NewMessages(), filepath.Join(dir, CacheName), cacheWith(time.Now())); err != nil {
		t.Fatalf("saveDiscoveryCache into a missing directory: %v", err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Fatalf("cache directory mode = %o, want 700", perm)
	}
}

func clashingCache() snapshot {
	shared := cachedModel{ID: "shared", Label: "shared", Arg: "shared", Route: "native"}
	return snapshot{Vendors: map[string]vendorDiscovery{
		"alpha": {FetchedAt: time.Now(), Models: []cachedModel{shared}},
		"beta":  {FetchedAt: time.Now(), Models: []cachedModel{shared}},
	}}
}

func TestClashWarnsOncePerCacheAcrossLoads(t *testing.T) {
	logs := captureDefaultLog(t)
	path := filepath.Join(t.TempDir(), CacheName)
	if err := saveDiscoveryCache(clitext.NewMessages(), path, clashingCache()); err != nil {
		t.Fatal(err)
	}
	models := discoveryIn(filepath.Dir(path))
	for range 5 {
		Offered(fakePlugins(), contracts.PolicyAll, models.Sources())
	}
	if count := strings.Count(logs.String(), "discovered model ID is served by another backend"); count != 1 {
		t.Fatalf("clash warnings over 5 loads of one cache = %d, want 1\n%s", count, logs.String())
	}
}

func TestClashWarnsOncePerIDPerCacheLoad(t *testing.T) {
	logs := captureDefaultLog(t)
	sources := Sources{discovered: clashingCache(), notices: newOnceNotices()}
	for range 5 {
		Offered(fakePlugins(), contracts.PolicyAll, sources)
	}
	if count := strings.Count(logs.String(), "discovered model ID is served by another backend"); count != 1 {
		t.Fatalf("clash warnings over 5 catalog builds = %d, want 1\n%s", count, logs.String())
	}
}

func TestConcurrentPersistKeepsEveryWriterVendor(t *testing.T) {
	dir := t.TempDir()
	for round := range 200 {
		path := filepath.Join(dir, fmt.Sprintf("models-%d.json", round))
		var group sync.WaitGroup
		errs := make(chan error, 2)
		start := make(chan struct{})
		for _, vendor := range []string{"alpha", "beta"} {
			group.Add(1)
			go func(vendor string) {
				defer group.Done()
				<-start
				errs <- persistRefreshed(t.Context(), clitext.NewMessages(), path, oneVendorCache(vendor), []Outcome{{Vendor: vendor, Refreshed: true}})
			}(vendor)
		}
		close(start)
		group.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatalf("round %d: persistRefreshed: %v", round, err)
			}
		}
		got, err := loadDiscoveryCache(clitext.NewMessages(), path)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.modelsOf("alpha")) != 1 || len(got.modelsOf("beta")) != 1 {
			t.Fatalf("round %d: two concurrent writers left %+v, want alpha and beta both kept", round, got.Vendors)
		}
	}
}

func oneVendorCache(vendor string) snapshot {
	return snapshot{Vendors: map[string]vendorDiscovery{
		vendor: {FetchedAt: time.Now(), Models: []cachedModel{{ID: vendor + "-live", Label: vendor, Arg: "live", Route: "native"}}},
	}}
}

func TestGatewayOnlyDropsNativeAnswersOfABackendThatIgnoresThePolicy(t *testing.T) {
	plugins := discoveringPlugins(liveAnswer(
		contracts.ModelSpec{ID: "leaked-native", Label: "Leaked", Arg: "leaked", Route: contracts.RouteNative},
		contracts.ModelSpec{ID: "via-gateway", Label: "Via", Arg: "via", Route: contracts.RouteGateway},
	))
	settings := discoverySettings{ttl: time.Hour, timeout: time.Second, policy: contracts.PolicyGatewayOnly}
	next, _ := discoveryIn(t.TempDir(), throughGateway).askStale(context.Background(), plugins, cacheWith(time.Now().Add(-2*time.Hour)), settings, time.Now(), true)
	ids := make(map[string]bool)
	for _, model := range next.Vendors["alpha"].Models {
		ids[model.ID] = true
	}
	if ids["leaked-native"] || !ids["via-gateway"] {
		t.Fatalf("gateway-only cache = %v, want via-gateway and no leaked-native", ids)
	}
}

func pluginsWithRetiredModel() []plugin.Plugin {
	return []plugin.Plugin{servingPlugin(
		"alpha",
		contracts.ModelSpec{ID: "a-visible", Label: "visible", Arg: "av", Route: contracts.RouteNative},
		contracts.ModelSpec{ID: "a-retired", Label: "retired", Arg: "ar", Route: contracts.RouteNative, Hidden: true},
	)}
}

func TestModelHiddenBySpecLeavesSelectorButResolves(t *testing.T) {
	plugins := pluginsWithRetiredModel()
	sources := servedSources(t, plugins)
	for _, entry := range Offered(plugins, contracts.PolicyAll, sources) {
		if entry.ID == "a-retired" {
			t.Fatal("spec-hidden model a-retired is still offered by the selector")
		}
	}
	entry, err := Lookup(plugins, contracts.PolicyAll, sources, "a-retired")
	if err != nil {
		t.Fatalf("hidden model a-retired no longer resolves: %v", err)
	}
	if !entry.Hidden {
		t.Fatal("resolved entry of a-retired is not marked hidden")
	}
}

func TestResolvingAHiddenModelWarnsWithoutSwitching(t *testing.T) {
	logs := captureDefaultLog(t)
	sources := servedSources(t, pluginsWithRetiredModel())
	sources.hidden = map[string]bool{"a-visible": true}
	entry, err := Lookup(pluginsWithRetiredModel(), contracts.PolicyAll, sources, "a-visible")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if entry.ID != "a-visible" {
		t.Fatalf("resolved %q, want the requested a-visible", entry.ID)
	}
	if !strings.Contains(logs.String(), "hidden from the selector") || !strings.Contains(logs.String(), "a-visible") {
		t.Fatalf("no warning for a resolved hidden model, logs: %s", logs.String())
	}
}

func TestResolvingAVisibleModelDoesNotWarn(t *testing.T) {
	logs := captureDefaultLog(t)
	if _, err := Lookup(pluginsWithRetiredModel(), contracts.PolicyAll, servedSources(t, pluginsWithRetiredModel()), "a-visible"); err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if strings.Contains(logs.String(), "hidden from the selector") {
		t.Fatalf("visible model produced a hidden warning: %s", logs.String())
	}
}

func TestCacheCarriesContextWindowAndHidden(t *testing.T) {
	path := filepath.Join(t.TempDir(), "models-discovered.json")
	want := cacheWith(time.Now(), cachedModel{ID: "a-live", Label: "A live", Arg: "live", Route: "native", ContextWindow: 400_000, Hidden: true})
	if err := saveDiscoveryCache(clitext.NewMessages(), path, want); err != nil {
		t.Fatalf("saveDiscoveryCache: %v", err)
	}
	got, err := loadDiscoveryCache(clitext.NewMessages(), path)
	if err != nil {
		t.Fatalf("loadDiscoveryCache: %v", err)
	}
	models := got.modelsOf("alpha")
	if len(models) != 1 || models[0].ContextWindow != 400_000 || !models[0].Hidden {
		t.Fatalf("round trip lost the window or the hidden flag: %+v", models)
	}
}

func TestToCachedKeepsContextWindowAndHidden(t *testing.T) {
	cached := toCached([]contracts.ModelSpec{{ID: "a-live", Route: contracts.RouteNative, ContextWindow: 400_000, Hidden: true}})
	if len(cached) != 1 || cached[0].ContextWindow != 400_000 || !cached[0].Hidden {
		t.Fatalf("toCached dropped the window or the hidden flag: %+v", cached)
	}
}

func saveDiscoveryCache(messages *clitext.Messages, path string, cache snapshot) error {
	return updateDiscoveryCache(context.Background(), messages, path, func(snapshot) snapshot { return cache })
}
