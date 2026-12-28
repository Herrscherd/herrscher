package agentlaunch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/usagefeed"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func newSeedBackend(ctx context.Context, messages *clitext.Messages, sess state.Session, keys *keyproxy.Proxy) (contracts.Backend, error) {
	return newSeedBackendOn(ctx, messages, sess, keys, nil)
}

func newSeedBackendOn(ctx context.Context, messages *clitext.Messages, sess state.Session, keys *keyproxy.Proxy, models *modelcatalog.Discovery) (contracts.Backend, error) {
	return ForSession(ctx, messages, sess, Means{Keys: keys, Models: models, Limits: usagefeed.NewLimitsCache()})
}

func TestBuildBackendForSelectsByVendor(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.Declare(&contracts.Default)

	var built string
	makePlugin := func(kind string) contracts.Plugin {
		return contracts.Plugin{
			Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend},
			Backend: func(context.Context, contracts.PluginConfig) (contracts.Backend, error) {
				built = kind
				return stubBackend{}, nil
			},
		}
	}
	contracts.Default.Register(makePlugin(backendfixture.Kind))
	contracts.Default.Register(makePlugin("otherkind"))

	if _, err := Build(context.Background(), clitext.NewMessages(), Request{Vendor: "otherkind", Cmd: "otherkind --model gum-5.6"}); err != nil {
		t.Fatalf("BuildBackendFor: %v", err)
	}
	if built != "otherkind" {
		t.Fatalf("built %q, want otherkind", built)
	}
}

func TestBuildBackendForInfersVendorFromCmd(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	t.Setenv(envx.BackendVar, "")

	var built string
	backendfixture.DeclareWith(&contracts.Default, nil, func(context.Context, contracts.PluginConfig) (contracts.Backend, error) {
		built = backendfixture.Kind
		return stubBackend{}, nil
	})
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "otherkind", Category: contracts.CategoryBackend, Config: []contracts.Setting{{Key: "cmd", Default: "otherkind"}}},
		Backend: func(context.Context, contracts.PluginConfig) (contracts.Backend, error) {
			built = "otherkind"
			return stubBackend{}, nil
		},
	})

	if _, err := Build(context.Background(), clitext.NewMessages(), Request{Cmd: "/usr/bin/" + backendfixture.Kind + " --model test-model --effort medium"}); err != nil {
		t.Fatalf("BuildBackendFor: %v", err)
	}
	if built != backendfixture.Kind {
		t.Fatalf("built %q, want %s: a vendorless session must run the backend its cmd names, not the first registered one", built, backendfixture.Kind)
	}
}

func TestNewSeedBackendResolvesRelativeWorktreeOnce(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.Declare(&contracts.Default)

	relative := filepath.Join(".herrscher-sessions", "instance", "worker")
	worker := filepath.Join(t.TempDir(), relative)
	if err := os.MkdirAll(worker, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(worker)

	var gotDir string
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "otherkind", Category: contracts.CategoryBackend},
		Backend: func(_ context.Context, cfg contracts.PluginConfig) (contracts.Backend, error) {
			gotDir = cfg.Settings["dir"]
			return stubBackend{}, nil
		},
	})

	sess := state.Session{Vendor: "otherkind", Worktree: relative}
	if _, err := newSeedBackend(context.Background(), clitext.NewMessages(), sess, nil); err != nil {
		t.Fatalf("newSeedBackend: %v", err)
	}
	if gotDir != worker {
		t.Fatalf("backend dir = %q, want already-resolved absolute cwd %q", gotDir, worker)
	}
}

func TestNewSeedBackendPropagatesSessionModelID(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.Declare(&contracts.Default)
	t.Setenv("HERRSCHER_ROUTE_POLICY", "")
	t.Setenv("NEUBLOX_GATEWAY_URL", "")
	t.Setenv("NEUBLOX_GATEWAY_TOKEN", "")

	sess := state.Session{Vendor: backendfixture.Kind, ModelID: "gum-gateway"}
	_, err := newSeedBackendOn(context.Background(), clitext.NewMessages(), sess, nil, listedModels(t, contracts.Default.Backends()))
	if err == nil {
		t.Fatal("newSeedBackend succeeded with a gateway-route model and no gateway credentials; want fail-closed error")
	}
	if !strings.Contains(err.Error(), "gateway") {
		t.Fatalf("error does not name the gateway model that cannot be reached: %v", err)
	}

	cmdOnly := state.Session{Vendor: backendfixture.Kind}
	if _, err := newSeedBackend(context.Background(), clitext.NewMessages(), cmdOnly, nil); err != nil {
		t.Fatalf("cmd path (no ModelID) failed: %v", err)
	}
}

func TestSeedBackendUsesTheStoredAccountThroughTheProxy(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.Declare(&contracts.Default)
	home := t.TempDir()
	t.Setenv("HOME", home)
	store := accounts.Store{Root: accounts.DefaultRoot(home)}
	name, err := contracts.ParseProfileName("perso")
	if err != nil {
		t.Fatal(err)
	}
	profileDir, err := store.Create(backendfixture.Kind, name)
	if err != nil {
		t.Fatal(err)
	}

	var seenKey atomic.Value
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		seenKey.Store(request.Header.Get("Authorization"))
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)
	keys := keysWithUpstream(t, upstream.URL, map[string]string{"KEY_MAIN": "sk-main"})

	settings := registerBackendWithSettings(t, func() (contracts.Backend, error) { return stubBackend{}, nil })
	if _, err := newSeedBackend(context.Background(), clitext.NewMessages(), state.Session{Vendor: backendfixture.Kind, Account: "perso"}, keys); err != nil {
		t.Fatalf("newSeedBackend: %v", err)
	}
	env := contracts.ParseEnvSetting(settings()["env"])
	if got, want := env[backendfixture.SessionConfigEnv], filepath.Join(profileDir, "herrscher-proxy", backendfixture.SessionConfigFile); got != want {
		t.Fatalf("%s = %q, want the config file in the stored account's proxy home %q", backendfixture.SessionConfigEnv, got, want)
	}
	token := env["TESTBACKEND_API_KEY"]
	if token == "" || token == "sk-main" {
		t.Fatalf("seed carries %q, want a grant token and never the real key", token)
	}
	if status := askProxy(t, env["TESTBACKEND_BASE_URL"], token); status != http.StatusOK {
		t.Fatalf("grant token status %d, want 200 through the proxy", status)
	}
	if got := seenKey.Load(); got != "Bearer sk-main" {
		t.Fatalf("upstream got key %v, want the real key injected by the proxy", got)
	}
}

func TestSeedBackendNeverCarriesTheGatewayTokenWithAProxy(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HERRSCHER_ROUTE_POLICY", "")
	t.Setenv("NEUBLOX_GATEWAY_URL", "https://gateway.example")
	t.Setenv("NEUBLOX_GATEWAY_TOKEN", "gateway-secret")
	keys := keysWithUpstream(t, "https://api.orchard.example", map[string]string{"KEY_MAIN": "sk-orchard"})

	var settings map[string]string
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.DeclareWith(&contracts.Default, nil, func(_ context.Context, cfg contracts.PluginConfig) (contracts.Backend, error) {
		settings = cfg.Settings
		return stubBackend{}, nil
	})
	if _, err := newSeedBackendOn(context.Background(), clitext.NewMessages(), state.Session{Vendor: backendfixture.Kind, ModelID: "gum-gateway"}, keys, listedModels(t, contracts.Default.Backends())); err != nil {
		t.Fatalf("newSeedBackend: %v", err)
	}
	for name, value := range contracts.ParseEnvSetting(settings["env"]) {
		if strings.Contains(value, "gateway-secret") {
			t.Fatalf("seed env %s carries the gateway token", name)
		}
	}
	if base := contracts.ParseEnvSetting(settings["env"])[backendfixture.BaseURLEnv]; !strings.HasPrefix(base, "http://127.0.0.1") {
		t.Fatalf("gateway base = %q, want the local key proxy", base)
	}
}
