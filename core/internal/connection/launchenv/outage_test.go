package launchenv_test

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

const overloadStatus = 529

type outageCase struct {
	name       string
	keys       []string
	overloaded int32
	vendor     string
	want       bool
}

func TestAnOutageIsAPoolWithEveryKeyOverloaded(t *testing.T) {
	cases := []outageCase{
		{name: "a single key answering 529", keys: []string{"solo"}, overloaded: 1, vendor: "banyan", want: true},
		{name: "a healthy pool", keys: []string{"first", "second"}, vendor: "banyan"},
		{name: "a vendor without routing", keys: []string{"solo"}, overloaded: 1, vendor: "ghost"},
		{name: "one key cooling on an overload, the other usable", keys: []string{"first", "second"}, overloaded: 1, vendor: "banyan"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { checkOutage(t, tc) })
	}
}

func checkOutage(t *testing.T, tc outageCase) {
	t.Helper()
	emptyRegistry(t)
	backendfixture.DeclareVendors(&plugin.Default)
	pool := config.ProviderKeys{BaseURL: overloadedFor(t, tc.overloaded)}
	for _, name := range tc.keys {
		pool.Sources = append(pool.Sources, config.KeySource{Name: name, Vault: name})
	}
	proxy := openProxy(t, pool, nil)
	if tc.overloaded > 0 {
		status := callProvider(t, proxy)
		if len(tc.keys) == 1 && status != overloadStatus {
			t.Fatalf("status %d, want the overload relayed", status)
		}
	}
	if got := launchenv.NewOutage(proxy, time.Now).Down(tc.vendor); got != tc.want {
		t.Fatalf("Down(%q) = %v, want %v", tc.vendor, got, tc.want)
	}
}

func TestNoOutageIsKnownWithoutAProxy(t *testing.T) {
	if launchenv.NewOutage(nil, time.Now).Down(backendfixture.Kind) {
		t.Fatal("a vendor is down although no key proxy runs")
	}
}

func overloadedFor(t *testing.T, overloaded int32) string {
	t.Helper()
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) <= overloaded {
			http.Error(writer, "overloaded", overloadStatus)
			return
		}
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)
	return upstream.URL
}

func callProvider(t *testing.T, proxy *keyproxy.Proxy) int {
	t.Helper()
	route, ok := proxy.Provider(backendfixture.Provider)
	if !ok {
		t.Fatal("provider route missing")
	}
	grant, err := proxy.Grant(route, keyproxy.Lease{Connection: "provider:" + backendfixture.Provider, Session: "session-1", Person: "person-1", Level: contracts.LevelWrite, TTL: time.Hour})
	if err != nil {
		t.Fatalf("grant: %v", err)
	}
	t.Cleanup(grant.Release)
	return askProxy(t, grant.BaseURL, grant.Token)
}
