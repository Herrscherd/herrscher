package host

import (
	"context"
	"net/url"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

func relayTestRoute(t *testing.T) keyproxy.Route {
	t.Helper()
	upstream, err := url.Parse("https://upstream.example")
	if err != nil {
		t.Fatal(err)
	}
	return keyproxy.Route{Upstream: upstream}
}

func relayTestProxy(t *testing.T) *keyproxy.Proxy {
	t.Helper()
	keys := &config.KeysConfig{Providers: map[string]config.ProviderKeys{
		backendfixture.Provider: {Sources: []config.KeySource{{Name: "main", Vault: "KEY_MAIN"}}},
	}}
	loader := keyproxy.Loader{Vault: func(_ context.Context, _ string) (string, error) { return "sk-main", nil }}
	proxy, err := keyproxy.Open(context.Background(), keys, loader, discardLogger(), nil)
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

func grantRelayed(t *testing.T, proxy *keyproxy.Proxy, connID string) {
	t.Helper()
	lease := keyproxy.Lease{Connection: connID, Session: "s1", Person: authz.LocalPersonID, Level: contracts.LevelAdmin, TTL: time.Hour}
	if _, err := proxy.Grant(relayTestRoute(t), lease); err != nil {
		t.Fatalf("Grant: %v", err)
	}
}

func TestRemovingAConnectionThroughItsVerbEndsItsGrants(t *testing.T) {
	fx := isolateTokenTest(t)
	fx.declareWithToken(t, shareTestConnection)
	proxy := relayTestProxy(t)
	grantRelayed(t, proxy, shareTestConnection)
	leases := &relay.Hub{}
	leases.Attach(proxy, nil)
	reg := connectionTestRegistry(t, fx.store, fx.catalog, leases, nil)

	if _, err := reg.Dispatch(WithLocalOperator(t.Context()), []string{"connection", "remove", shareTestConnection}); err != nil {
		t.Fatalf("connection remove: %v", err)
	}
	if left := leases.Revoke(shareTestConnection, ""); left != 0 {
		t.Fatalf("after remove %d grants still live, want 0", left)
	}
}
