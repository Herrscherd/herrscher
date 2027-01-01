package modelcatalog

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const alphaHome = "ALPHA_HOME"

type signingVendor struct {
	kind   string
	models []contracts.ModelSpec
	err    error
	asked  int
}

func (v *signingVendor) plugin() plugin.Plugin {
	return plugin.Plugin{
		Manifest: contracts.Manifest{Kind: v.kind, Category: contracts.CategoryBackend},
		Declaration: &backend.Declaration{
			Login: backend.LoginDeclaration{Command: []string{v.kind, "login"}, Form: backend.LoginBrowser},
			Home:  backend.HomeDeclaration{Env: alphaHome},
		},
		Discover: func(context.Context, plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
			v.asked++
			return v.models, v.err
		},
	}
}

func signInModels(t *testing.T, cache snapshot, change ...func(*Needs)) *Discovery {
	t.Helper()
	t.Setenv(envModelsDiscover, "")
	t.Setenv(EnvRoutePolicy, "")
	models := discoveryIn(t.TempDir(), change...)
	if err := saveDiscoveryCache(models.messages, models.cachePath(), cache); err != nil {
		t.Fatal(err)
	}
	return models
}

func savedAlpha(t *testing.T, models *Discovery) vendorDiscovery {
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
	alpha := &signingVendor{kind: "alpha", err: plugin.ErrSignedOut}
	plugins := []plugin.Plugin{alpha.plugin()}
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
		"signed out":             {false, plugin.ErrSignedOut, true},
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
	outcomes := []Outcome{{Vendor: "alpha", SignedOut: true, remarked: true, Err: plugin.ErrSignedOut}}
	if err := persistRefreshed(t.Context(), models.messages, models.cachePath(), next, outcomes); err != nil {
		t.Fatal(err)
	}
	if saved := savedAlpha(t, models); saved.SignedOut || saved.Models[0].ID != "a-new" {
		t.Fatalf("entry = %+v, want the newer sign-in untouched", saved)
	}
}

func TestTheDefaultAccountThenTheNativeLoginThenTheOthersAreAsked(t *testing.T) {
	logins := loginsOf([]Account{
		{Vendor: "alpha", Env: map[string]string{alphaHome: "/first"}},
		{Vendor: "alpha", Env: map[string]string{alphaHome: "/main"}, Default: true},
		{Vendor: "alpha", Env: map[string]string{alphaHome: "/last"}},
	})
	var homes []string
	discover := func(signedInAt string) plugin.ModelDiscoverer {
		return func(_ context.Context, access plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
			home := access.Getenv(alphaHome)
			homes = append(homes, home)
			if home != signedInAt {
				return nil, plugin.ErrSignedOut
			}
			return []contracts.ModelSpec{nativeModel("a-1")}, nil
		}
	}
	access := plugin.DiscoveryAccess{Getenv: func(string) string { return "native" }}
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
	if answer := discoverSignedIn(t.Context(), discover("nowhere"), access, logins.of("beta")); !errors.Is(answer.err, plugin.ErrSignedOut) || !slices.Equal(homes, []string{"native"}) {
		t.Fatalf("vendor without account = %+v after %v, want signed out after the native login", answer, homes)
	}
}

func TestStoredAccountsAreAskedForTheirModels(t *testing.T) {
	const dir = "/work"
	models := signInModels(t, emptyDiscoveryCache(), func(needs *Needs) {
		needs.Accounts = func() ([]Account, error) {
			return []Account{{Vendor: "alpha", Env: map[string]string{alphaHome: dir}}}, nil
		}
	})
	alpha := &signingVendor{kind: "alpha"}
	declared := alpha.plugin()
	declared.Discover = func(_ context.Context, access plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
		if access.Getenv(alphaHome) != dir {
			return nil, plugin.ErrSignedOut
		}
		return []contracts.ModelSpec{nativeModel("a-1")}, nil
	}
	if _, err := models.RefreshVendor(t.Context(), []plugin.Plugin{declared}, "alpha"); err != nil {
		t.Fatal(err)
	}
	if saved := savedAlpha(t, models); saved.SignedOut || len(saved.Models) != 1 {
		t.Fatalf("entry = %+v, want the model of the stored account", saved)
	}
}

func TestAnUnknownModelAsksTheSignedOutVendorsAgain(t *testing.T) {
	models := signInModels(t, snapshot{Vendors: map[string]vendorDiscovery{
		"alpha": {SignedOut: true},
		"beta":  {FetchedAt: time.Now(), Models: []cachedModel{{ID: "b-1", Route: "native"}}},
	}})
	synctest.Test(t, func(t *testing.T) {
		alpha := &signingVendor{kind: "alpha", err: plugin.ErrSignedOut}
		beta := &signingVendor{kind: "beta", models: []contracts.ModelSpec{nativeModel("b-1")}}
		plugins := []plugin.Plugin{alpha.plugin(), beta.plugin()}
		models.EnsureListedFor(t.Context(), plugins, "b-1")
		if alpha.asked != 0 {
			t.Fatal("a known model asked the signed out vendor")
		}
		models.EnsureListedFor(t.Context(), plugins, "a-1")
		models.EnsureListedFor(t.Context(), plugins, "a-1")
		if alpha.asked != 1 {
			t.Fatalf("signed out vendor asked %d times in a row, want once", alpha.asked)
		}
		time.Sleep(unlistedRetryAfter)
		alpha.models, alpha.err = []contracts.ModelSpec{nativeModel("a-1")}, nil
		models.EnsureListedFor(t.Context(), plugins, "a-1")
		if _, err := Lookup(plugins, contracts.PolicyAll, models.Sources(), "a-1"); err != nil {
			t.Fatalf("model of the vendor just signed in: %v", err)
		}
		if beta.asked != 0 {
			t.Fatalf("signed in vendor asked %d times, want never", beta.asked)
		}
	})
}

func TestAVendorWaitingForALoginIsNotAListingFailure(t *testing.T) {
	models := signInModels(t, emptyDiscoveryCache())
	alpha := &signingVendor{kind: "alpha", err: plugin.ErrSignedOut}
	if err := models.EnsureListed(t.Context(), []plugin.Plugin{alpha.plugin()}); err != nil {
		t.Fatalf("EnsureListed = %v, want no failure", err)
	}
}

func TestRefreshVendorAsksOnlyThatVendorWhateverItsAge(t *testing.T) {
	models := signInModels(t, cacheWith(time.Now(), cachedModel{ID: "a-old", Route: "native"}))
	alpha := &signingVendor{kind: "alpha", models: []contracts.ModelSpec{nativeModel("a-new")}}
	beta := &signingVendor{kind: "beta"}
	plugins := []plugin.Plugin{alpha.plugin(), beta.plugin()}
	refreshed, err := models.RefreshVendor(t.Context(), plugins, "alpha")
	if err != nil || alpha.asked != 1 || beta.asked != 0 {
		t.Fatalf("err %v, alpha asked %d, beta asked %d, want only alpha", err, alpha.asked, beta.asked)
	}
	if len(refreshed) != 1 || refreshed[0].Vendor != "alpha" || !refreshed[0].Refreshed {
		t.Fatalf("outcomes = %+v, want alpha refreshed alone", refreshed)
	}
	unlisted, err := models.RefreshVendor(t.Context(), plugins, "gamma")
	if err != nil || len(unlisted) != 0 {
		t.Fatalf("vendor without listing = %+v %v, want no outcome", unlisted, err)
	}
}

func TestSignedOutVendorsAreNamedWithTheirLoginCommand(t *testing.T) {
	alpha, beta := &signingVendor{kind: "alpha"}, &signingVendor{kind: "beta"}
	plugins := []plugin.Plugin{alpha.plugin(), beta.plugin()}
	sources := Sources{discovered: snapshot{Vendors: map[string]vendorDiscovery{
		"alpha": {SignedOut: true},
		"beta":  {Models: []cachedModel{{ID: "b-1", Route: "native"}}},
	}}}
	t.Setenv(envModelsDiscover, "")
	logins := sources.PendingLogins(plugins, contracts.PolicyAll)
	if !slices.Equal(logins, []PendingLogin{{Vendor: "alpha", Command: "alpha login"}}) {
		t.Fatalf("logins = %+v, want alpha only", logins)
	}
	if got := sources.PendingLogins(plugins, contracts.PolicyGatewayOnly); len(got) != 0 {
		t.Fatalf("logins under gateway-only = %+v, want none", got)
	}
	_, err := Lookup(plugins, contracts.PolicyAll, sources, "a-1")
	unknown, ok := errors.AsType[*UnknownModelError](err)
	if !ok {
		t.Fatalf("err = %v, want UnknownModelError", err)
	}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		if got := unknown.Phrase(clitext.NewMessages(), lang); !strings.Contains(got, "alpha (`alpha login`)") || strings.Contains(got, "beta") {
			t.Fatalf("%s error = %q, want alpha and its login", lang, got)
		}
	}
	t.Setenv(envModelsDiscover, "beta")
	if got := sources.PendingLogins(plugins, contracts.PolicyAll); len(got) != 0 {
		t.Fatalf("logins of a vendor that is never asked = %+v, want none", got)
	}
}

func TestAVendorWithoutADeclaredLoginIsNeverGivenACommand(t *testing.T) {
	alpha := &signingVendor{kind: "alpha", err: plugin.ErrSignedOut}
	undeclared := alpha.plugin()
	undeclared.Declaration = nil
	models := signInModels(t, snapshot{Vendors: map[string]vendorDiscovery{"alpha": {SignedOut: true}}})
	sources := Sources{discovered: snapshot{Vendors: map[string]vendorDiscovery{"alpha": {SignedOut: true}}}}
	if got := sources.PendingLogins([]plugin.Plugin{undeclared}, contracts.PolicyAll); len(got) != 0 {
		t.Fatalf("logins = %+v, want none", got)
	}
	answer, err := models.RefreshVendor(t.Context(), []plugin.Plugin{undeclared}, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if len(answer) != 1 || !answer[0].SignedOut || answer[0].Login != "" {
		t.Fatalf("outcomes = %+v, want alpha signed out without a command", answer)
	}
}
