package host

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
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

func registerTokenKind(t *testing.T, upstream string) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	plugin := testBackendPlugin(relayTokenKind)
	plugin.Declaration = &contracts.BackendDeclaration{
		Token:    contracts.TokenDeclaration{Env: relayTokenEnv, VaultPrefix: "tokkind-oauth", SetupCommand: []string{relayTokenKind, "setup-token"}},
		Gateway:  contracts.GatewayEnv{BaseURLEnv: relayBaseURLEnv, Provider: "tokkind-pool", Auth: contracts.GatewayAuthBearer},
		Upstream: contracts.UpstreamDeclaration{BaseURL: upstream, Auth: contracts.GatewayAuthBearer},
	}
	contracts.Default.Register(plugin)
	backendfixture.DeclarePool(&contracts.Default, backendfixture.Provider, contracts.UpstreamDeclaration{BaseURL: "https://api.testpool.example", Auth: contracts.GatewayAuthBearer})
}

func TestConnectionTokenRouteEndsWhenTheConnectionIsRemoved(t *testing.T) {
	upstream := &recordingUpstream{}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	registerTokenKind(t, server.URL)
	fx := isolateTokenTest(t)
	fx.declareWithToken(t, relayConnection)
	proxy := relayTestProxy(t)
	leases := &relay.Hub{}
	leases.Attach(proxy, nil)
	req := BackendRequest{Connection: relayConnection, AccountRoot: fx.accounts, Keys: proxy, Session: "s1", Person: authz.LocalPersonID, holder: fx.standing()}
	access, err := req.credentials(clitext.NewMessages()).Session(t.Context(), relayTokenKind, launchenv.Access{})
	if err != nil {
		t.Fatalf("Session: %v", err)
	}
	defer access.Release()

	reg := connectionTestRegistry(t, fx.store, fx.catalog, leases, nil)
	if _, err := reg.Dispatch(WithLocalOperator(t.Context()), []string{"connection", "remove", relayConnection}); err != nil {
		t.Fatalf("connection remove: %v", err)
	}

	if status := askProxy(t, access.Env[relayBaseURLEnv]+relayAPIPath, access.Env[relayTokenEnv]); status != http.StatusUnauthorized {
		t.Fatalf("call after connection remove got %d, want 401", status)
	}
	if got := upstream.received(); len(got) != 0 {
		t.Fatalf("revoked call reached upstream with %q", got)
	}
}
