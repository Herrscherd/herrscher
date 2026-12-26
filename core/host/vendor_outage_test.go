package host

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

const overloadStatus = 529

func overloadedUpstream(t *testing.T) string {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, "overloaded", overloadStatus)
	}))
	t.Cleanup(upstream.Close)
	return upstream.URL
}

func openKeyProxy(t *testing.T, upstreamURL string) *keyproxy.Proxy {
	t.Helper()
	pool := config.ProviderKeys{BaseURL: upstreamURL, Sources: []config.KeySource{{Name: "solo", Vault: "SOLO"}}}
	keysConfig := &config.KeysConfig{Providers: map[string]config.ProviderKeys{backendfixture.Provider: pool}}
	loader := keyproxy.Loader{Vault: func(context.Context, string) (string, error) { return "solo-value", nil }}
	proxy, err := keyproxy.Open(t.Context(), keysConfig, loader, slog.New(slog.DiscardHandler), nil)
	if err != nil {
		t.Fatalf("open key proxy: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := proxy.Close(context.Background()); closeErr != nil {
			t.Errorf("close key proxy: %v", closeErr)
		}
	})
	return proxy
}

func relayOneCall(t *testing.T, proxy *keyproxy.Proxy) int {
	t.Helper()
	route, ok := proxy.Provider(backendfixture.Provider)
	if !ok {
		t.Fatal("provider route missing")
	}
	lease := keyproxy.Lease{Connection: "provider:" + backendfixture.Provider, Session: "session-1", Person: "person-1", Level: contracts.LevelWrite, TTL: time.Hour}
	grant, err := proxy.Grant(route, lease)
	if err != nil {
		t.Fatalf("grant: %v", err)
	}
	t.Cleanup(grant.Release)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, grant.BaseURL+"/v1/messages", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Api-Key", grant.Token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if _, readErr := io.Copy(io.Discard, response.Body); readErr != nil {
		t.Fatal(readErr)
	}
	if closeErr := response.Body.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	return response.StatusCode
}
