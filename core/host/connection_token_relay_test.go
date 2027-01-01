package host

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
)

const (
	relayTokenKind     = "tokkind"
	relayTokenEnv      = "TOKKIND_OAUTH_TOKEN"
	relayBaseURLEnv    = "TOKKIND_BASE_URL"
	relayConnection    = "tokkind:work"
	relayAPIPath       = "/v1/messages"
	relayRequestHeader = "Authorization"
)

type recordingUpstream struct {
	mu     sync.Mutex
	bearer []string
}

func (u *recordingUpstream) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	u.mu.Lock()
	u.bearer = append(u.bearer, request.Header.Get(relayRequestHeader))
	u.mu.Unlock()
	writer.WriteHeader(http.StatusOK)
}

func (u *recordingUpstream) received() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.bearer...)
}

func registerTokenKind(t *testing.T, upstream string) func() map[string]string {
	t.Helper()
	var handed map[string]string
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	declared := testBackendPlugin(relayTokenKind)
	declared.Declaration = &backend.Declaration{
		Token:    backend.TokenDeclaration{Env: relayTokenEnv, VaultPrefix: "tokkind-oauth", SetupCommand: []string{relayTokenKind, "setup-token"}},
		Gateway:  backend.GatewayEnv{BaseURLEnv: relayBaseURLEnv, Provider: "tokkind-pool", Auth: backend.GatewayAuthBearer},
		Upstream: backend.UpstreamDeclaration{BaseURL: upstream, Auth: backend.GatewayAuthBearer},
	}
	declared.Backend = func(_ context.Context, cfg contracts.PluginConfig) (backend.Backend, error) {
		handed = backend.ParseEnvSetting(cfg.Get("env"))
		return seedBackend{}, nil
	}
	plugin.Default.Register(declared)
	backendfixture.DeclarePool(&plugin.Default, backendfixture.Provider, backend.UpstreamDeclaration{BaseURL: "https://api.testpool.example", Auth: backend.GatewayAuthBearer})
	return func() map[string]string { return handed }
}

func postStatus(t *testing.T, url, token string) int {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Api-Key", token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if closeErr := response.Body.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	return response.StatusCode
}

func TestConnectionTokenRouteEndsWhenTheConnectionIsRemoved(t *testing.T) {
	upstream := &recordingUpstream{}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	handed := registerTokenKind(t, server.URL)
	fx := isolateTokenTest(t)
	fx.declareWithToken(t, relayConnection)
	proxy := relayTestProxy(t)
	leases := relay.New(proxy, nil)
	req := agentlaunch.Request{Vendor: relayTokenKind, Connection: relayConnection, AccountRoot: fx.accounts, Keys: proxy, Session: "s1", Person: authz.LocalPersonID, Holder: fx.standing()}
	engine, err := agentlaunch.Build(t.Context(), clitext.NewMessages(), req)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := engine.Close(); closeErr != nil {
			t.Errorf("close the backend: %v", closeErr)
		}
	})
	env := handed()

	reg := connectionTestRegistry(t, fx.store, fx.catalog, leases, nil)
	if _, err := reg.Dispatch(WithLocalOperator(t.Context()), []string{"connection", "remove", relayConnection}); err != nil {
		t.Fatalf("connection remove: %v", err)
	}

	if status := postStatus(t, env[relayBaseURLEnv]+relayAPIPath, env[relayTokenEnv]); status != http.StatusUnauthorized {
		t.Fatalf("call after connection remove got %d, want 401", status)
	}
	if got := upstream.received(); len(got) != 0 {
		t.Fatalf("revoked call reached upstream with %q", got)
	}
}
