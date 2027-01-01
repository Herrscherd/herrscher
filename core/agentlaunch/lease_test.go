package agentlaunch

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

func keysWithUpstream(t *testing.T, upstream string, env map[string]string) *keyproxy.Proxy {
	t.Helper()
	keys := &config.KeysConfig{Providers: map[string]config.ProviderKeys{
		backendfixture.Provider: {BaseURL: upstream, Sources: []config.KeySource{{Name: "main", Vault: "KEY_MAIN"}}},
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

func askProxy(t *testing.T, base, token string) int {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, base+"/v1/messages", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Api-Key", token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, response.Body); err != nil {
		t.Fatal(err)
	}
	if closeErr := response.Body.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	return response.StatusCode
}

func registerBackendWithSettings(t *testing.T, build func() (backend.Backend, error)) func() map[string]string {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	var captured map[string]string
	backendfixture.DeclareWith(&plugin.Default, nil, func(_ context.Context, cfg contracts.PluginConfig) (backend.Backend, error) {
		captured = cfg.Settings
		return build()
	})
	return func() map[string]string { return captured }
}

func TestClosingTheBackendEndsItsKeyGrant(t *testing.T) {
	var upstreamCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		upstreamCalls.Add(1)
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)
	settings := registerBackendWithSettings(t, func() (backend.Backend, error) { return stubBackend{}, nil })
	keys := keysWithUpstream(t, upstream.URL, map[string]string{"KEY_MAIN": "sk-main"})

	engine, err := Build(context.Background(), clitext.NewMessages(), Request{Vendor: backendfixture.Kind, AccountRoot: t.TempDir(), Keys: keys})
	if err != nil {
		t.Fatalf("BuildBackendFor: %v", err)
	}
	env := backend.ParseEnvSetting(settings()["env"])
	token, base := env["TESTBACKEND_API_KEY"], env["TESTBACKEND_BASE_URL"]
	if status := askProxy(t, base, token); status != http.StatusOK {
		t.Fatalf("while the backend lives: status %d, want 200", status)
	}
	if err := engine.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	calls := upstreamCalls.Load()
	if status := askProxy(t, base, token); status != http.StatusUnauthorized {
		t.Fatalf("after Close: status %d, want 401", status)
	}
	if got := upstreamCalls.Load(); got != calls {
		t.Fatalf("upstream reached %d more times with a revoked token", got-calls)
	}
}

func TestFailedBackendConstructionEndsItsKeyGrant(t *testing.T) {
	var upstreamCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		upstreamCalls.Add(1)
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)
	settings := registerBackendWithSettings(t, func() (backend.Backend, error) { return nil, errors.New("boom") })
	keys := keysWithUpstream(t, upstream.URL, map[string]string{"KEY_MAIN": "sk-main"})

	if _, err := Build(context.Background(), clitext.NewMessages(), Request{Vendor: backendfixture.Kind, AccountRoot: t.TempDir(), Keys: keys}); err == nil {
		t.Fatal("BuildBackendFor error = nil, want the plugin error")
	}
	env := backend.ParseEnvSetting(settings()["env"])
	if status := askProxy(t, env["TESTBACKEND_BASE_URL"], env["TESTBACKEND_API_KEY"]); status != http.StatusUnauthorized {
		t.Fatalf("token of a failed build: status %d, want 401", status)
	}
	if got := upstreamCalls.Load(); got != 0 {
		t.Fatalf("upstream reached %d times with a grant of a failed build", got)
	}
}
