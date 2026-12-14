package host

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

const overloadStatus = 529

type keyOutageCase struct {
	name         string
	keys         []string
	overload     bool
	overloadOnce bool
	vendor       string
	want         bool
}

func TestKeyOutageReadsTheOverloadOfTheVendorPool(t *testing.T) {
	cases := []keyOutageCase{
		{name: "a single key answering 529", keys: []string{"solo"}, overload: true, vendor: "banyan", want: true},
		{name: "a healthy pool", keys: []string{"first", "second"}, vendor: "banyan", want: false},
		{name: "a vendor without routing", keys: []string{"solo"}, overload: true, vendor: "ghost", want: false},
		{name: "one key cooling on an overload, the other usable", keys: []string{"first", "second"}, overloadOnce: true, vendor: "banyan", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkKeyOutage(t, tc)
		})
	}
}

func checkKeyOutage(t *testing.T, tc keyOutageCase) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.DeclareVendors(&contracts.Default)
	proxy := openKeyProxy(t, startVendorUpstream(t, tc.overload, tc.overloadOnce), tc.keys...)
	if tc.overload || tc.overloadOnce {
		relayOverload(t, proxy, tc.overload)
	}

	if got := (keyOutage{keys: proxy}).Down(tc.vendor); got != tc.want {
		t.Fatalf("Down(%q) = %v, want %v", tc.vendor, got, tc.want)
	}
}

func startVendorUpstream(t *testing.T, overloadAll, overloadOnce bool) string {
	t.Helper()
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		if overloadAll || (overloadOnce && calls.Add(1) == 1) {
			http.Error(writer, "overloaded", overloadStatus)
			return
		}
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)
	return upstream.URL
}

func relayOverload(t *testing.T, proxy *keyproxy.Proxy, wantOverload bool) {
	t.Helper()
	if status := relayOneCall(t, proxy); wantOverload && status != overloadStatus {
		t.Fatalf("status %d, want the overload relayed", status)
	}
}

func openKeyProxy(t *testing.T, upstreamURL string, keys ...string) *keyproxy.Proxy {
	t.Helper()
	env := make(map[string]string, len(keys))
	sources := make([]config.KeySource, 0, len(keys))
	for index, value := range keys {
		name := fmt.Sprintf("K%d", index)
		env[name] = value
		sources = append(sources, config.KeySource{Name: name, Vault: name})
	}
	loader := keyproxy.Loader{Vault: func(_ context.Context, name string) (string, error) { return env[name], nil }}
	keysConfig := &config.KeysConfig{Providers: map[string]config.ProviderKeys{backendfixture.Provider: {BaseURL: upstreamURL, Sources: sources}}}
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
