package agentlaunch

import (
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

func profileRoot(t *testing.T, names ...string) (string, accounts.Store) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "accounts")
	store := accounts.Store{Root: root}
	for _, raw := range names {
		name, err := contracts.ParseProfileName(raw)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.Create(backendfixture.Kind, name); err != nil {
			t.Fatal(err)
		}
	}
	return root, store
}

func keysWith(t *testing.T, env map[string]string) *keyproxy.Proxy {
	t.Helper()
	keys := &config.KeysConfig{Providers: map[string]config.ProviderKeys{
		backendfixture.Provider: {Sources: []config.KeySource{{Name: "main", Vault: "KEY_MAIN"}}},
	}}
	loader := keyproxy.Loader{Vault: func(_ context.Context, name string) (string, error) { return env[name], nil }}
	proxy, err := keyproxy.Open(context.Background(), keys, loader, slog.New(slog.DiscardHandler), nil)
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

func TestSpawnGetsTheProfileTheProxyAndItsOwnCommand(t *testing.T) {
	var got contracts.PluginConfig
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	backendfixture.DeclareWith(&plugin.Default, nil, func(_ context.Context, cfg contracts.PluginConfig) (backend.Backend, error) {
		got = cfg
		return stubBackend{}, nil
	})
	root, store := profileRoot(t, "perso")
	keys := keysWith(t, map[string]string{"KEY_MAIN": "real-value"})
	engine, err := Build(context.Background(), clitext.NewMessages(), Request{
		Vendor: backendfixture.Kind, Cmd: backendfixture.Kind, AccountRoot: root, Account: "perso", Keys: keys,
	})
	if err != nil {
		t.Fatalf("BuildBackendFor: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := engine.Close(); closeErr != nil {
			t.Errorf("close: %v", closeErr)
		}
	})
	if cmd := got.Get("cmd"); cmd != backendfixture.Kind {
		t.Fatalf("cmd = %q, want the declared command", cmd)
	}
	env := backend.ParseEnvSetting(got.Get("env"))
	if !strings.HasPrefix(env[backendfixture.GatewayKeyEnv], "hsk_") || !strings.HasPrefix(env[backendfixture.BaseURLEnv], "http://127.0.0.1:") {
		t.Fatalf("env = %v, want the proxy token and base URL", env)
	}
	if env[backendfixture.SessionConfigEnv] != filepath.Join(dirOf(t, store, backendfixture.Kind, mustProfile(t, "perso")), "herrscher-proxy", backendfixture.SessionConfigFile) {
		t.Fatalf("%s = %q, want the config file in the proxy home", backendfixture.SessionConfigEnv, env[backendfixture.SessionConfigEnv])
	}
}
