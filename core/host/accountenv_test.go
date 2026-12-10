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
	"github.com/Herrscherd/herrscher/core/declaration"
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

func TestNativeClaudeSpawnCarriesNoProfileVariable(t *testing.T) {
	root, _ := profileRoot(t, declaration.Claude, "perso")
	env, _, err := sessionEnv(context.Background(), newHostMessages(), BackendRequest{AccountRoot: root}, declaration.Claude, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	if len(env) != 0 {
		t.Fatalf("native spawn env = %v, want none", env)
	}
}

func TestSessionAccountWinsOverTheVendorDefault(t *testing.T) {
	root, store := profileRoot(t, declaration.Claude, "perso", "boulot")
	perso, err := contracts.ParseProfileName("perso")
	if err != nil {
		t.Fatal(err)
	}
	if setErr := store.SetDefault(declaration.Claude, perso); setErr != nil {
		t.Fatal(setErr)
	}
	env, _, err := sessionEnv(context.Background(), newHostMessages(), BackendRequest{AccountRoot: root, Account: "boulot"}, declaration.Claude, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	want := dirOf(t, store, declaration.Claude, mustProfile(t, "boulot"))
	if env["CLAUDE_CONFIG_DIR"] != want {
		t.Fatalf("CLAUDE_CONFIG_DIR = %q, want the session profile %q", env["CLAUDE_CONFIG_DIR"], want)
	}
}

func TestDefaultProfileAppliesWhenTheSessionChoosesNone(t *testing.T) {
	root, store := profileRoot(t, declaration.Codex, "perso")
	if err := store.SetDefault(declaration.Codex, mustProfile(t, "perso")); err != nil {
		t.Fatal(err)
	}
	env, _, err := sessionEnv(context.Background(), newHostMessages(), BackendRequest{AccountRoot: root}, declaration.Codex, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	if env["CODEX_HOME"] != dirOf(t, store, declaration.Codex, mustProfile(t, "perso")) {
		t.Fatalf("CODEX_HOME = %q, want the vendor default", env["CODEX_HOME"])
	}
}

func TestGatewayRouteIgnoresTheProfile(t *testing.T) {
	root, _ := profileRoot(t, declaration.Claude, "perso")
	gateway := modelRoute{env: map[string]string{"ANTHROPIC_BASE_URL": "https://gw.example"}}
	env, _, err := sessionEnv(context.Background(), newHostMessages(), BackendRequest{AccountRoot: root, Account: "perso"}, declaration.Claude, gateway)
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	if _, ok := env["CLAUDE_CONFIG_DIR"]; ok || env["ANTHROPIC_BASE_URL"] != "https://gw.example" {
		t.Fatalf("gateway env = %v, want the gateway pair only", env)
	}
}

func TestCodexProfileGoesThroughTheProxyInItsOwnHome(t *testing.T) {
	root, _ := profileRoot(t, declaration.Codex, "perso")
	keys := keysWith(t, "openai", map[string]string{"KEY_MAIN": "sk-real"})
	env, _, err := sessionEnv(context.Background(), newHostMessages(), BackendRequest{AccountRoot: root, Account: "perso", Keys: keys}, declaration.Codex, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	home := filepath.Join(root, declaration.Codex, "perso", codexProxyHomeDir)
	if env["CODEX_HOME"] != home {
		t.Fatalf("CODEX_HOME = %q, want %q", env["CODEX_HOME"], home)
	}
	if _, ok := env["OPENAI_BASE_URL"]; ok {
		t.Fatal("OPENAI_BASE_URL set: the codex backend would replace the profile home")
	}
	if !strings.HasPrefix(env[codexProxyGrantEnv], "hsk_") {
		t.Fatalf("%s = %q, want a proxy grant", codexProxyGrantEnv, env[codexProxyGrantEnv])
	}
	written, err := os.ReadFile(filepath.Join(home, codexProxyConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(written), `base_url = "http://127.0.0.1:`) || !strings.Contains(string(written), `env_key = "HERRSCHER_KEY_PROXY_GRANT"`) {
		t.Fatalf("codex proxy config = %s", written)
	}
}

func TestGatewayRouteGoesThroughTheProxyWhenEnabled(t *testing.T) {
	keys := keysWith(t, "anthropic", map[string]string{"KEY_MAIN": "sk-ant-real"})
	getenv := func(name string) string {
		return map[string]string{EnvGatewayURL: "https://gw.example/anthropic", EnvGatewayToken: "nbx-secret-token"}[name]
	}
	entry := CatalogEntry{ID: "neublox-claude", Vendor: declaration.Claude, Route: contracts.RouteGateway}
	env, _, err := spawnEnvVia(newHostMessages(), entry, getenv, keys)
	if err != nil {
		t.Fatalf("spawnEnvVia: %v", err)
	}
	if !strings.HasPrefix(env["ANTHROPIC_BASE_URL"], "http://127.0.0.1:") {
		t.Fatalf("base URL = %q, want the loopback proxy", env["ANTHROPIC_BASE_URL"])
	}
	if !strings.HasPrefix(env["ANTHROPIC_API_KEY"], "hsk_") {
		t.Fatalf("API key = %q, want a proxy grant", env["ANTHROPIC_API_KEY"])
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
	entry := CatalogEntry{ID: "neublox-claude", Vendor: declaration.Claude, Route: contracts.RouteGateway}
	env, _, err := spawnEnvVia(newHostMessages(), entry, getenv, nil)
	if err != nil {
		t.Fatalf("spawnEnvVia: %v", err)
	}
	if env["ANTHROPIC_BASE_URL"] != "https://gw.example/anthropic" || env["ANTHROPIC_API_KEY"] != "nbx-secret-token" {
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
		{Name: "a", Vendor: declaration.Claude, ResumeToken: "t"},
		{Name: "b", Vendor: declaration.Claude, Account: "perso", ResumeToken: "t"},
		{Name: "c", Vendor: declaration.Claude},
		{Name: "d", Vendor: declaration.Codex, ResumeToken: "t"},
	}
	got := resumingUnder(sessions, declaration.Claude)
	if len(got) != 1 || got[0] != "a" {
		t.Fatalf("resumingUnder = %v, want [a]", got)
	}
}

func TestClaudeProxySpawnHoldsOnlyTheGrant(t *testing.T) {
	root, _ := profileRoot(t, declaration.Claude)
	keys := keysWith(t, "anthropic", map[string]string{"KEY_MAIN": "sk-ant-real-value"})
	env, _, err := sessionEnv(context.Background(), newHostMessages(), BackendRequest{AccountRoot: root, Keys: keys}, declaration.Claude, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	if !strings.HasPrefix(env["ANTHROPIC_BASE_URL"], "http://127.0.0.1:") {
		t.Fatalf("base URL = %q, want the loopback proxy", env["ANTHROPIC_BASE_URL"])
	}
	if !strings.HasPrefix(env["ANTHROPIC_API_KEY"], "hsk_") {
		t.Fatalf("key = %q, want an ephemeral proxy token", env["ANTHROPIC_API_KEY"])
	}
	for name, value := range env {
		if strings.Contains(value, "sk-ant-real-value") {
			t.Fatalf("%s carries the real key", name)
		}
	}
}

func TestCursorWithoutProfileNeedsNoEnv(t *testing.T) {
	env, _, err := sessionEnv(context.Background(), newHostMessages(), BackendRequest{AccountRoot: t.TempDir()}, declaration.Cursor, modelRoute{})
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
		{Name: "explicite", Vendor: declaration.Claude, Account: "perso"},
		{Name: "defaut", Vendor: declaration.Claude},
		{Name: "autre", Vendor: declaration.Claude, Account: "boulot"},
		{Name: "codex", Vendor: declaration.Codex},
	}
	if got := profileUsers(sessions, declaration.Claude, "perso", false); !slices.Equal(got, []string{"explicite"}) {
		t.Fatalf("users of a non-default profile = %v, want the session that chose it", got)
	}
	if got := profileUsers(sessions, declaration.Claude, "perso", true); !slices.Equal(got, []string{"explicite", "defaut"}) {
		t.Fatalf("users of the default profile = %v, want the chooser and the follower", got)
	}
	if got := profileUsers(sessions, declaration.Claude, "boulot", false); !slices.Equal(got, []string{"autre"}) {
		t.Fatalf("users of boulot = %v, want autre only", got)
	}
}

func TestGrokProfileGoesThroughTheXAIProxy(t *testing.T) {
	root, store := profileRoot(t, declaration.Grok, "perso")
	keys := keysWith(t, config.ProviderXAI, map[string]string{"KEY_MAIN": "xai-real-value"})
	env, release, err := sessionEnv(context.Background(), newHostMessages(), BackendRequest{AccountRoot: root, Account: "perso", Keys: keys}, declaration.Grok, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	defer release()
	if env["GROK_HOME"] != dirOf(t, store, declaration.Grok, mustProfile(t, "perso")) {
		t.Fatalf("GROK_HOME = %q, want the profile directory", env["GROK_HOME"])
	}
	if base := env[grokAPIBaseURLEnv]; !strings.HasPrefix(base, "http://127.0.0.1:") || !strings.HasSuffix(base, "/v1") {
		t.Fatalf("base URL = %q, want the loopback proxy under /v1", base)
	}
	if !strings.HasPrefix(env[grokKeyVariable], "hsk_") {
		t.Fatalf("key = %q, want an ephemeral proxy token", env[grokKeyVariable])
	}
	for name, value := range env {
		if strings.Contains(value, "xai-real-value") {
			t.Fatalf("%s carries the real key", name)
		}
	}
}

func TestGrokSpawnGetsTheProfileTheProxyAndItsOwnCommand(t *testing.T) {
	var got contracts.PluginConfig
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.Declare(&contracts.Default)
	for _, kind := range []string{declaration.Claude, declaration.Grok} {
		contracts.Default.Register(contracts.Plugin{
			Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend, Config: []contracts.Setting{{Key: "cmd", Default: kind}}},
			Backend: func(_ context.Context, cfg contracts.PluginConfig) (contracts.Backend, error) {
				got = cfg
				return seedBackend{}, nil
			},
		})
	}
	root, store := profileRoot(t, declaration.Grok, "perso")
	keys := keysWith(t, config.ProviderXAI, map[string]string{"KEY_MAIN": "xai-real-value"})
	backend, err := BuildBackendFor(context.Background(), NewMessages(), BackendRequest{
		Vendor: declaration.Grok, Cmd: declaration.Claude, AccountRoot: root, Account: "perso", Keys: keys,
	})
	if err != nil {
		t.Fatalf("BuildBackendFor: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := backend.Close(); closeErr != nil {
			t.Errorf("close: %v", closeErr)
		}
	})
	if cmd := got.Get("cmd"); cmd != declaration.Grok {
		t.Fatalf("cmd = %q, want the grok default instead of the claude command", cmd)
	}
	env := contracts.ParseEnvSetting(got.Get("env"))
	if env["GROK_HOME"] != dirOf(t, store, declaration.Grok, mustProfile(t, "perso")) {
		t.Fatalf("GROK_HOME = %q, want the profile directory", env["GROK_HOME"])
	}
	if !strings.HasPrefix(env[grokKeyVariable], "hsk_") || !strings.HasSuffix(env[grokAPIBaseURLEnv], "/v1") {
		t.Fatalf("env = %v, want the proxy token and base URL", env)
	}
}

func TestACommandOfTheSessionVendorIsKept(t *testing.T) {
	plugins := []contracts.Plugin{testBackendPlugin(declaration.Claude), testBackendPlugin(declaration.Grok)}
	cases := []struct{ vendor, cmd, want string }{
		{declaration.Grok, "claude --model x", ""},
		{declaration.Grok, "grok --debug", "grok --debug"},
		{declaration.Grok, "/opt/wrapper.sh", "/opt/wrapper.sh"},
		{declaration.Claude, "claude", "claude"},
	}
	for _, c := range cases {
		if got := commandFor(c.vendor, c.cmd, plugins); got != c.want {
			t.Errorf("commandFor(%q, %q) = %q, want %q", c.vendor, c.cmd, got, c.want)
		}
	}
}
