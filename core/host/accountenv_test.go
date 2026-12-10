package host

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

func profileRoot(t *testing.T, vendor string, names ...string) (string, accounts.Store) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "accounts")
	store := accounts.Store{Root: root}
	for _, raw := range names {
		name, err := contracts.ParseProfileName(raw)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.Create(vendor, name); err != nil {
			t.Fatal(err)
		}
	}
	return root, store
}

func keysWith(t *testing.T, provider string, env map[string]string) *keyproxy.Proxy {
	t.Helper()
	keys := &config.KeysConfig{Providers: map[string]config.ProviderKeys{
		provider: {Sources: []config.KeySource{{Name: "main", Vault: "KEY_MAIN"}}},
	}}
	loader := keyproxy.Loader{Vault: func(_ context.Context, name string) (string, error) { return env[name], nil }}
	proxy, err := keyproxy.Open(context.Background(), keys, loader, discardLogger())
	if err != nil {
		t.Fatalf("keyproxy.Open: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := proxy.Close(context.Background()); closeErr != nil {
			t.Errorf("close key proxy: %v", closeErr)
		}
	})
	return proxy
}

func TestNativeSpawnCarriesNoProfileVariable(t *testing.T) {
	root, _ := profileRoot(t, backendfixture.Kind, "perso")
	env, _, err := sessionEnv(context.Background(), newHostMessages(), BackendRequest{AccountRoot: root}, backendfixture.Kind, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	if len(env) != 0 {
		t.Fatalf("native spawn env = %v, want none", env)
	}
}

func TestSessionAccountWinsOverTheVendorDefault(t *testing.T) {
	root, store := profileRoot(t, backendfixture.Kind, "perso", "boulot")
	perso, err := contracts.ParseProfileName("perso")
	if err != nil {
		t.Fatal(err)
	}
	if setErr := store.SetDefault(backendfixture.Kind, perso); setErr != nil {
		t.Fatal(setErr)
	}
	env, _, err := sessionEnv(context.Background(), newHostMessages(), BackendRequest{AccountRoot: root, Account: "boulot"}, backendfixture.Kind, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	want := dirOf(t, store, backendfixture.Kind, mustProfile(t, "boulot"))
	if env[backendfixture.HomeEnv] != want {
		t.Fatalf("CLAUDE_CONFIG_DIR = %q, want the session profile %q", env[backendfixture.HomeEnv], want)
	}
}

func TestDefaultProfileAppliesWhenTheSessionChoosesNone(t *testing.T) {
	root, store := profileRoot(t, backendfixture.Kind, "perso")
	if err := store.SetDefault(backendfixture.Kind, mustProfile(t, "perso")); err != nil {
		t.Fatal(err)
	}
	env, _, err := sessionEnv(context.Background(), newHostMessages(), BackendRequest{AccountRoot: root}, backendfixture.Kind, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	if env["CODEX_HOME"] != dirOf(t, store, backendfixture.Kind, mustProfile(t, "perso")) {
		t.Fatalf("CODEX_HOME = %q, want the vendor default", env["CODEX_HOME"])
	}
}

func TestGatewayRouteIgnoresTheProfile(t *testing.T) {
	root, _ := profileRoot(t, backendfixture.Kind, "perso")
	gateway := modelRoute{env: map[string]string{backendfixture.BaseURLEnv: "https://gw.example"}}
	env, _, err := sessionEnv(context.Background(), newHostMessages(), BackendRequest{AccountRoot: root, Account: "perso"}, backendfixture.Kind, gateway)
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	if _, ok := env[backendfixture.HomeEnv]; ok || env[backendfixture.BaseURLEnv] != "https://gw.example" {
		t.Fatalf("gateway env = %v, want the gateway pair only", env)
	}
}

func TestGatewayRouteGoesThroughTheProxyWhenEnabled(t *testing.T) {
	keys := keysWith(t, backendfixture.Provider, map[string]string{"KEY_MAIN": "sk-ant-real"})
	getenv := func(name string) string {
		return map[string]string{EnvGatewayURL: "https://gw.example/anthropic", EnvGatewayToken: "nbx-secret-token"}[name]
	}
	entry := CatalogEntry{ID: "neublox-claude", Vendor: backendfixture.Kind, Route: contracts.RouteGateway}
	env, _, err := spawnEnvVia(newHostMessages(), entry, getenv, keys)
	if err != nil {
		t.Fatalf("spawnEnvVia: %v", err)
	}
	if !strings.HasPrefix(env[backendfixture.BaseURLEnv], "http://127.0.0.1:") {
		t.Fatalf("base URL = %q, want the loopback proxy", env[backendfixture.BaseURLEnv])
	}
	if !strings.HasPrefix(env[backendfixture.GatewayKeyEnv], "hsk_") {
		t.Fatalf("API key = %q, want a proxy grant", env[backendfixture.GatewayKeyEnv])
	}
	for _, value := range env {
		if strings.Contains(value, "nbx-secret-token") {
			t.Fatal("the projet-a token reached the vendor child env")
		}
	}
}

func TestGatewayRouteWithoutProxyKeepsTheGatewayPair(t *testing.T) {
	getenv := func(name string) string {
		return map[string]string{EnvGatewayURL: "https://gw.example/anthropic", EnvGatewayToken: "nbx-secret-token"}[name]
	}
	entry := CatalogEntry{ID: "neublox-claude", Vendor: backendfixture.Kind, Route: contracts.RouteGateway}
	env, _, err := spawnEnvVia(newHostMessages(), entry, getenv, nil)
	if err != nil {
		t.Fatalf("spawnEnvVia: %v", err)
	}
	if env[backendfixture.BaseURLEnv] != "https://gw.example/anthropic" || env[backendfixture.GatewayKeyEnv] != "nbx-secret-token" {
		t.Fatalf("gateway env = %v, want the gateway pair", env)
	}
}

func TestAccountChangeIsBlockedOnlyWithAConversationUnderAnotherAccount(t *testing.T) {
	cases := []struct {
		name    string
		sess    state.Session
		profile string
		fresh   bool
		blocked bool
	}{
		{"no conversation yet", state.Session{Account: "perso"}, "pro", false, false},
		{"same account", state.Session{Account: "perso", ResumeToken: "t"}, "perso", false, false},
		{"conversation, other account", state.Session{Account: "perso", ResumeToken: "t"}, "pro", false, true},
		{"conversation, fresh", state.Session{Account: "perso", ResumeToken: "t"}, "pro", true, false},
	}
	for _, tc := range cases {
		if got := accountChangeBlocked(tc.sess, tc.profile, tc.fresh); got != tc.blocked {
			t.Fatalf("%s: blocked = %v, want %v", tc.name, got, tc.blocked)
		}
	}
}

func TestResumingUnderFollowsOnlySessionsWithoutAnAccount(t *testing.T) {
	sessions := []state.Session{
		{Name: "a", Vendor: backendfixture.Kind, ResumeToken: "t"},
		{Name: "b", Vendor: backendfixture.Kind, Account: "perso", ResumeToken: "t"},
		{Name: "c", Vendor: backendfixture.Kind},
		{Name: "d", Vendor: backendfixture.Kind, ResumeToken: "t"},
	}
	got := resumingUnder(sessions, backendfixture.Kind)
	if len(got) != 1 || got[0] != "a" {
		t.Fatalf("resumingUnder = %v, want [a]", got)
	}
}

func TestProxySpawnHoldsOnlyTheGrant(t *testing.T) {
	root, _ := profileRoot(t, backendfixture.Kind)
	keys := keysWith(t, backendfixture.Provider, map[string]string{"KEY_MAIN": "real-value"})
	env, _, err := sessionEnv(context.Background(), newHostMessages(), BackendRequest{AccountRoot: root, Keys: keys}, backendfixture.Kind, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	if !strings.HasPrefix(env[backendfixture.BaseURLEnv], "http://127.0.0.1:") {
		t.Fatalf("base URL = %q, want the loopback proxy", env[backendfixture.BaseURLEnv])
	}
	if !strings.HasPrefix(env[backendfixture.GatewayKeyEnv], "hsk_") {
		t.Fatalf("key = %q, want an ephemeral proxy token", env[backendfixture.GatewayKeyEnv])
	}
	for name, value := range env {
		if strings.Contains(value, "real-value") {
			t.Fatalf("%s carries the real key", name)
		}
	}
}

func TestCursorWithoutProfileNeedsNoEnv(t *testing.T) {
	env, _, err := sessionEnv(context.Background(), newHostMessages(), BackendRequest{AccountRoot: t.TempDir()}, backendfixture.Kind, modelRoute{})
	if err != nil || len(env) != 0 {
		t.Fatalf("cursor sessionEnv = %v %v, want an empty env and no error", env, err)
	}
}

func mustProfile(t *testing.T, raw string) contracts.ProfileName {
	t.Helper()
	name, err := contracts.ParseProfileName(raw)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

func dirOf(t *testing.T, store accounts.Store, vendor string, name contracts.ProfileName) string {
	t.Helper()
	dir, err := store.Dir(vendor, name)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestProfileUsersCountsSessionsFollowingTheDefault(t *testing.T) {
	sessions := []state.Session{
		{Name: "explicite", Vendor: backendfixture.Kind, Account: "perso"},
		{Name: "defaut", Vendor: backendfixture.Kind},
		{Name: "autre", Vendor: backendfixture.Kind, Account: "boulot"},
		{Name: "codex", Vendor: backendfixture.Kind},
	}
	if got := profileUsers(sessions, backendfixture.Kind, "perso", false); !slices.Equal(got, []string{"explicite"}) {
		t.Fatalf("users of a non-default profile = %v, want the session that chose it", got)
	}
	if got := profileUsers(sessions, backendfixture.Kind, "perso", true); !slices.Equal(got, []string{"explicite", "defaut"}) {
		t.Fatalf("users of the default profile = %v, want the chooser and the follower", got)
	}
	if got := profileUsers(sessions, backendfixture.Kind, "boulot", false); !slices.Equal(got, []string{"autre"}) {
		t.Fatalf("users of boulot = %v, want autre only", got)
	}
}

func TestProfileGoesThroughTheProxyInItsOwnHome(t *testing.T) {
	root, _ := profileRoot(t, backendfixture.Kind, "perso")
	keys := keysWith(t, backendfixture.Provider, map[string]string{"KEY_MAIN": "real-value"})
	env, _, err := sessionEnv(context.Background(), newHostMessages(), BackendRequest{AccountRoot: root, Account: "perso", Keys: keys}, backendfixture.Kind, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	home := filepath.Join(root, backendfixture.Kind, "perso", proxyHomeDir)
	if env[backendfixture.SessionConfigEnv] != filepath.Join(home, backendfixture.SessionConfigFile) {
		t.Fatalf("%s = %q, want the config file in the proxy home %q", backendfixture.SessionConfigEnv, env[backendfixture.SessionConfigEnv], home)
	}
	if _, ok := env[backendfixture.HomeEnv]; ok {
		t.Fatalf("%s set: the gateway route would replace the proxy home", backendfixture.HomeEnv)
	}
	if !strings.HasPrefix(env[backendfixture.GatewayKeyEnv], "hsk_") {
		t.Fatalf("%s = %q, want a proxy grant", backendfixture.GatewayKeyEnv, env[backendfixture.GatewayKeyEnv])
	}
	written, err := os.ReadFile(filepath.Join(home, backendfixture.SessionConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(written), `"base_url":"http://127.0.0.1:`) {
		t.Fatalf("gateway config = %s", written)
	}
}

func TestSpawnGetsTheProfileTheProxyAndItsOwnCommand(t *testing.T) {
	var got contracts.PluginConfig
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.Declare(&contracts.Default)
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: backendfixture.Kind, Category: contracts.CategoryBackend, Config: []contracts.Setting{{Key: "cmd", Default: backendfixture.Kind}}},
		Backend: func(_ context.Context, cfg contracts.PluginConfig) (contracts.Backend, error) {
			got = cfg
			return seedBackend{}, nil
		},
	})
	root, store := profileRoot(t, backendfixture.Kind, "perso")
	keys := keysWith(t, backendfixture.Provider, map[string]string{"KEY_MAIN": "real-value"})
	backend, err := BuildBackendFor(context.Background(), NewMessages(), BackendRequest{
		Vendor: backendfixture.Kind, Cmd: backendfixture.Kind, AccountRoot: root, Account: "perso", Keys: keys,
	})
	if err != nil {
		t.Fatalf("BuildBackendFor: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := backend.Close(); closeErr != nil {
			t.Errorf("close: %v", closeErr)
		}
	})
	if cmd := got.Get("cmd"); cmd != backendfixture.Kind {
		t.Fatalf("cmd = %q, want the declared command", cmd)
	}
	env := contracts.ParseEnvSetting(got.Get("env"))
	if !strings.HasPrefix(env[backendfixture.GatewayKeyEnv], "hsk_") || !strings.HasPrefix(env[backendfixture.BaseURLEnv], "http://127.0.0.1:") {
		t.Fatalf("env = %v, want the proxy token and base URL", env)
	}
	if env[backendfixture.SessionConfigEnv] != filepath.Join(dirOf(t, store, backendfixture.Kind, mustProfile(t, "perso")), proxyHomeDir, backendfixture.SessionConfigFile) {
		t.Fatalf("%s = %q, want the config file in the proxy home", backendfixture.SessionConfigEnv, env[backendfixture.SessionConfigEnv])
	}
}

func TestACommandOwnedByAnotherKindIsDropped(t *testing.T) {
	plugins := []contracts.Plugin{testBackendPlugin(backendfixture.Kind), testBackendPlugin("otherkind")}
	cases := []struct{ vendor, cmd, want string }{
		{backendfixture.Kind, "otherkind --model x", ""},
		{backendfixture.Kind, "/opt/wrapper.sh", "/opt/wrapper.sh"},
		{backendfixture.Kind, backendfixture.Kind, backendfixture.Kind},
		{"otherkind", "otherkind --debug", "otherkind --debug"},
	}
	for _, c := range cases {
		if got := commandFor(c.vendor, c.cmd, plugins); got != c.want {
			t.Errorf("commandFor(%q, %q) = %q, want %q", c.vendor, c.cmd, got, c.want)
		}
	}
}
