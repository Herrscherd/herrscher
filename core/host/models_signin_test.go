package host

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const alphaHome = "ALPHA_HOME"

type signingVendor struct {
	kind   string
	models []contracts.ModelSpec
	err    error
	asked  int
}

func (v *signingVendor) plugin() contracts.Plugin {
	return contracts.Plugin{
		Manifest: contracts.Manifest{Kind: v.kind, Category: contracts.CategoryBackend},
		Declaration: &contracts.BackendDeclaration{
			Login: contracts.LoginDeclaration{Command: []string{v.kind, "login"}, Form: contracts.LoginBrowser},
			Home:  contracts.HomeDeclaration{Env: alphaHome},
		},
		Discover: func(context.Context, contracts.DiscoveryAccess) ([]contracts.ModelSpec, error) {
			v.asked++
			return v.models, v.err
		},
	}
}

func signInModels(t *testing.T, cache discoveryCache) *ModelDiscovery {
	t.Helper()
	t.Setenv(envModelsDiscover, "")
	t.Setenv(EnvRoutePolicy, "")
	t.Setenv("HOME", t.TempDir())
	models := newModelDiscovery(clitext.NewMessages(), filepath.Join(t.TempDir(), "state.json"))
	if err := saveDiscoveryCache(models.messages, models.cachePath(), cache); err != nil {
		t.Fatal(err)
	}
	return models
}

func savedAlpha(t *testing.T, models *ModelDiscovery) vendorDiscovery {
	t.Helper()
	cache, err := loadDiscoveryCache(models.messages, models.cachePath())
	if err != nil {
		t.Fatal(err)
	}
	return cache.Vendors["alpha"]
}

func TestASignedOutVendorKeepsItsListAndIsAskedAtEveryCheck(t *testing.T) {
	fetchedAt := time.Now()
	models := signInModels(t, cacheWith(fetchedAt, cachedModel{ID: "a-old", Route: "native"}))
	alpha := &signingVendor{kind: "alpha", err: contracts.ErrSignedOut}
	plugins := []contracts.Plugin{alpha.plugin()}
	if _, err := models.RefreshVendor(t.Context(), plugins, "alpha"); err != nil {
		t.Fatal(err)
	}
	saved := savedAlpha(t, models)
	if !saved.SignedOut || len(saved.Models) != 1 || !saved.FetchedAt.Equal(fetchedAt) {
		t.Fatalf("entry of a signed out vendor = %+v, want its list and its date kept", saved)
	}
	alpha.models, alpha.err = []contracts.ModelSpec{nativeModel("a-new")}, nil
	if _, err := models.refresh(t.Context(), plugins, false); err != nil {
		t.Fatal(err)
	}
	if saved := savedAlpha(t, models); saved.SignedOut || saved.Models[0].ID != "a-new" {
		t.Fatalf("entry after the login = %+v, want a-new and no mark", saved)
	}
}

func TestOnlyALoginAnswerChangesTheSignedOutMark(t *testing.T) {
	cases := map[string]struct {
		before bool
		err    error
		want   bool
	}{
		"signed out":             {false, contracts.ErrSignedOut, true},
		"cli removed":            {true, exec.ErrNotFound, false},
		"failure once out":       {true, errModelsOffline, true},
		"failure once signed in": {false, errModelsOffline, false},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			if got := (vendorDiscovery{SignedOut: test.before}).signedOutAfter(test.err); got != test.want {
				t.Fatalf("signed out after %v = %t, want %t", test.err, got, test.want)
			}
		})
	}
}

func TestASignedOutAnswerDoesNotEraseANewerSignIn(t *testing.T) {
	started := time.Now()
	models := signInModels(t, cacheWith(started.Add(time.Minute), cachedModel{ID: "a-new", Route: "native"}))
	next := cacheWith(started, cachedModel{ID: "a-old", Route: "native"})
	entry := next.Vendors["alpha"]
	entry.SignedOut = true
	next.Vendors["alpha"] = entry
	outcomes := []discoveryOutcome{{Vendor: "alpha", SignedOut: true, remarked: true, Err: contracts.ErrSignedOut}}
	if err := persistRefreshed(t.Context(), models.messages, models.cachePath(), next, outcomes); err != nil {
		t.Fatal(err)
	}
	if saved := savedAlpha(t, models); saved.SignedOut || saved.Models[0].ID != "a-new" {
		t.Fatalf("entry = %+v, want the newer sign-in untouched", saved)
	}
}

func TestTheDefaultAccountThenTheNativeLoginThenTheOthersAreAsked(t *testing.T) {
	alpha := &signingVendor{kind: "alpha"}
	registerPlugins(t, []contracts.Plugin{alpha.plugin()})
	logins := loginsOf([]accounts.Profile{
		{Vendor: "alpha", Name: "first", Dir: "/first"},
		{Vendor: "alpha", Name: "main", Dir: "/main", Default: true},
		{Vendor: "alpha", Name: "last", Dir: "/last"},
	})
	var homes []string
	discover := func(signedInAt string) contracts.ModelDiscoverer {
		return func(_ context.Context, access contracts.DiscoveryAccess) ([]contracts.ModelSpec, error) {
			home := access.Getenv(alphaHome)
			homes = append(homes, home)
			if home != signedInAt {
				return nil, contracts.ErrSignedOut
			}
			return []contracts.ModelSpec{nativeModel("a-1")}, nil
		}
	}
	access := contracts.DiscoveryAccess{Getenv: func(string) string { return "native" }}
	cases := map[string]struct {
		signedInAt string
		want       []string
	}{
		"default": {"/main", []string{"/main"}},
		"native":  {"native", []string{"/main", "native"}},
		"other":   {"/last", []string{"/main", "native", "/first", "/last"}},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			homes = nil
			answer := discoverSignedIn(t.Context(), discover(test.signedInAt), access, logins.of("alpha"))
			if answer.err != nil || len(answer.models) != 1 || !slices.Equal(homes, test.want) {
				t.Fatalf("answer = %+v after %v, want one model after %v", answer, homes, test.want)
			}
		})
	}
	homes = nil
	if answer := discoverSignedIn(t.Context(), discover("nowhere"), access, logins.of("beta")); !errors.Is(answer.err, contracts.ErrSignedOut) || !slices.Equal(homes, []string{"native"}) {
		t.Fatalf("vendor without account = %+v after %v, want signed out after the native login", answer, homes)
	}
}

func TestStoredAccountsAreAskedForTheirModels(t *testing.T) {
	models := signInModels(t, emptyDiscoveryCache())
	alpha := &signingVendor{kind: "alpha"}
	plugin := alpha.plugin()
	registerPlugins(t, []contracts.Plugin{plugin})
	store, err := accountStore(models.messages, BackendRequest{})
	if err != nil {
		t.Fatal(err)
	}
	dir, err := store.Create("alpha", "work")
	if err != nil {
		t.Fatal(err)
	}
	plugin.Discover = func(_ context.Context, access contracts.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		if access.Getenv(alphaHome) != dir {
			return nil, contracts.ErrSignedOut
		}
		return []contracts.ModelSpec{nativeModel("a-1")}, nil
	}
	if _, err := models.RefreshVendor(t.Context(), []contracts.Plugin{plugin}, "alpha"); err != nil {
		t.Fatal(err)
	}
	if saved := savedAlpha(t, models); saved.SignedOut || len(saved.Models) != 1 {
		t.Fatalf("entry = %+v, want the model of the stored account", saved)
	}
}

func TestAnUnknownModelAsksTheSignedOutVendorsAgain(t *testing.T) {
	models := signInModels(t, discoveryCache{Vendors: map[string]vendorDiscovery{
		"alpha": {SignedOut: true},
		"beta":  {FetchedAt: time.Now(), Models: []cachedModel{{ID: "b-1", Route: "native"}}},
	}})
	synctest.Test(t, func(t *testing.T) {
		alpha := &signingVendor{kind: "alpha", err: contracts.ErrSignedOut}
		beta := &signingVendor{kind: "beta", models: []contracts.ModelSpec{nativeModel("b-1")}}
		plugins := []contracts.Plugin{alpha.plugin(), beta.plugin()}
		models.ensureListedFor(t.Context(), plugins, "b-1")
		if alpha.asked != 0 {
			t.Fatal("a known model asked the signed out vendor")
		}
		models.ensureListedFor(t.Context(), plugins, "a-1")
		models.ensureListedFor(t.Context(), plugins, "a-1")
		if alpha.asked != 1 {
			t.Fatalf("signed out vendor asked %d times in a row, want once", alpha.asked)
		}
		time.Sleep(unlistedRetryAfter)
		alpha.models, alpha.err = []contracts.ModelSpec{nativeModel("a-1")}, nil
		models.ensureListedFor(t.Context(), plugins, "a-1")
		if _, err := LookupModel(plugins, contracts.PolicyAll, models.Sources(), "a-1"); err != nil {
			t.Fatalf("model of the vendor just signed in: %v", err)
		}
		if beta.asked != 0 {
			t.Fatalf("signed in vendor asked %d times, want never", beta.asked)
		}
	})
}

func TestAVendorWaitingForALoginIsNotAListingFailure(t *testing.T) {
	models := signInModels(t, emptyDiscoveryCache())
	alpha := &signingVendor{kind: "alpha", err: contracts.ErrSignedOut}
	if err := models.EnsureListed(t.Context(), []contracts.Plugin{alpha.plugin()}); err != nil {
		t.Fatalf("EnsureListed = %v, want no failure", err)
	}
}

func TestRefreshVendorAsksOnlyThatVendorWhateverItsAge(t *testing.T) {
	models := signInModels(t, cacheWith(time.Now(), cachedModel{ID: "a-old", Route: "native"}))
	alpha := &signingVendor{kind: "alpha", models: []contracts.ModelSpec{nativeModel("a-new")}}
	beta := &signingVendor{kind: "beta"}
	plugins := []contracts.Plugin{alpha.plugin(), beta.plugin()}
	refreshed, err := models.RefreshVendor(t.Context(), plugins, "alpha")
	if err != nil || alpha.asked != 1 || beta.asked != 0 {
		t.Fatalf("err %v, alpha asked %d, beta asked %d, want only alpha", err, alpha.asked, beta.asked)
	}
	if got := refreshed.Text(clitext.NewMessages(), i18n.English); !strings.HasPrefix(got, "alpha ") || strings.Contains(got, "\n") {
		t.Fatalf("text = %q, want one line about alpha", got)
	}
	unlisted, err := models.RefreshVendor(t.Context(), plugins, "gamma")
	if err != nil || unlisted.Text(clitext.NewMessages(), i18n.English) != "" {
		t.Fatalf("vendor without listing = %+v %v, want nothing to say", unlisted, err)
	}
}

func TestSignedOutVendorsAreNamedWithTheirLoginCommand(t *testing.T) {
	alpha, beta := &signingVendor{kind: "alpha"}, &signingVendor{kind: "beta"}
	plugins := []contracts.Plugin{alpha.plugin(), beta.plugin()}
	sources := Sources{discovered: discoveryCache{Vendors: map[string]vendorDiscovery{
		"alpha": {SignedOut: true},
		"beta":  {Models: []cachedModel{{ID: "b-1", Route: "native"}}},
	}}}
	t.Setenv(envModelsDiscover, "")
	logins := sources.pendingLogins(plugins, contracts.PolicyAll)
	if !slices.Equal(logins, []pendingLogin{{Vendor: "alpha", Command: "alpha login"}}) {
		t.Fatalf("logins = %+v, want alpha only", logins)
	}
	if got := sources.pendingLogins(plugins, contracts.PolicyGatewayOnly); len(got) != 0 {
		t.Fatalf("logins under gateway-only = %+v, want none", got)
	}
	cliMessages := clitext.NewMessages()
	want := "alpha        non connecté : lancez `alpha login`, puis `herrscher models refresh`"
	if got := modelsListText(t, cliMessages, i18n.French, nil, logins); got != want {
		t.Fatalf("list = %q, want %q", got, want)
	}
	if got := modelsRefreshText(cliMessages, i18n.French, []discoveryOutcome{{Vendor: "alpha", Login: "alpha login", SignedOut: true, Err: contracts.ErrSignedOut}}); got != want {
		t.Fatalf("refresh = %q, want %q", got, want)
	}
	_, err := LookupModel(plugins, contracts.PolicyAll, sources, "a-1")
	unknown, ok := errors.AsType[*unknownModelError](err)
	if !ok {
		t.Fatalf("err = %v, want unknownModelError", err)
	}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		if got := unknown.Phrase(clitext.NewMessages(), lang); !strings.Contains(got, "alpha (`alpha login`)") || strings.Contains(got, "beta") {
			t.Fatalf("%s error = %q, want alpha and its login", lang, got)
		}
	}
	t.Setenv(envModelsDiscover, "beta")
	if got := sources.pendingLogins(plugins, contracts.PolicyAll); len(got) != 0 {
		t.Fatalf("logins of a vendor that is never asked = %+v, want none", got)
	}
}

func TestAVendorWithoutADeclaredLoginIsNeverGivenACommand(t *testing.T) {
	alpha := &signingVendor{kind: "alpha", err: contracts.ErrSignedOut}
	undeclared := alpha.plugin()
	undeclared.Declaration = nil
	models := signInModels(t, discoveryCache{Vendors: map[string]vendorDiscovery{"alpha": {SignedOut: true}}})
	sources := Sources{discovered: discoveryCache{Vendors: map[string]vendorDiscovery{"alpha": {SignedOut: true}}}}
	if got := sources.pendingLogins([]contracts.Plugin{undeclared}, contracts.PolicyAll); len(got) != 0 {
		t.Fatalf("logins = %+v, want none", got)
	}
	answer, err := models.RefreshVendor(t.Context(), []contracts.Plugin{undeclared}, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	const want = "alpha        non connecté : connectez-vous chez ce fournisseur, puis `herrscher models refresh`"
	if got := answer.Text(clitext.NewMessages(), i18n.French); got != want {
		t.Fatalf("refresh = %q, want %q", got, want)
	}
}

func TestModelsListJSONNamesTheSignedOutVendors(t *testing.T) {
	cases := map[string]struct {
		logins []pendingLogin
		want   string
	}{
		"none": {Sources{}.pendingLogins(nil, contracts.PolicyAll), `[]`},
		"one":  {[]pendingLogin{{Vendor: "alpha", Command: "alpha login"}}, `[{"vendor":"alpha","command":"alpha login"}]`},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			out, err := modelsListJSON(nil, test.logins)
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]json.RawMessage
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatal(err)
			}
			if string(got["signedOut"]) != test.want {
				t.Fatalf("signedOut = %s, want %s", got["signedOut"], test.want)
			}
		})
	}
}
