package keyproxy

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/config"
)

func TestSingleKeyOverloadMarksTheProviderDown(t *testing.T) {
	upstream := &stubUpstream{respond: func(string) (int, string) {
		return statusOverloaded, "overloaded"
	}}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	proxy := openProxy(t, server.URL, config.ProviderKeys{}, "solo")

	status, _ := post(t, grantFor(t, proxy), `{}`)

	if status != statusOverloaded {
		t.Fatalf("status %d, want 529 relayed", status)
	}
	pools := proxy.Pools(time.Now())
	if len(pools) != 1 || pools[0].LastStatus != statusOverloaded || !pools[0].Overloaded() {
		t.Fatalf("Pools = %+v, want the single key cooling after 529 and the provider down", pools)
	}
}

func TestSingleKeyStillServesAfterOverload(t *testing.T) {
	calls := 0
	upstream := &stubUpstream{respond: func(string) (int, string) {
		calls++
		if calls == 1 {
			return statusOverloaded, "overloaded"
		}
		return http.StatusOK, "answer"
	}}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	proxy := openProxy(t, server.URL, config.ProviderKeys{}, "solo")
	grant := grantFor(t, proxy)

	post(t, grant, `{}`)
	status, body := post(t, grant, `{}`)

	if status != http.StatusOK || body != "answer" {
		t.Fatalf("second call got %d %q, want the single key still forwarded", status, body)
	}
}

func TestOverloadOfOneKeyIsNotAProviderOutage(t *testing.T) {
	upstream := &stubUpstream{respond: func(key string) (int, string) {
		if key == "first" {
			return statusOverloaded, "overloaded"
		}
		return http.StatusOK, "answer"
	}}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	proxy := openProxy(t, server.URL, config.ProviderKeys{}, "first", "second")

	post(t, grantFor(t, proxy), `{}`)

	pools := proxy.Pools(time.Now())
	if len(pools) != 1 || pools[0].Usable != 1 || pools[0].Overloaded() {
		t.Fatalf("Pools = %+v, want one usable key and no outage", pools)
	}
}

func TestPoolStateOverloadedNeedsEveryKeyCoolingOnAnOverloadStatus(t *testing.T) {
	cases := map[string]struct {
		state PoolState
		want  bool
	}{
		"every key cooling on 529":         {state: PoolState{Keys: 2, Usable: 0, OverloadedKeys: 2, LastStatus: statusOverloaded}, want: true},
		"every key cooling on 503":         {state: PoolState{Keys: 1, Usable: 0, OverloadedKeys: 1, LastStatus: http.StatusServiceUnavailable}, want: true},
		"a key still usable":               {state: PoolState{Keys: 2, Usable: 1, OverloadedKeys: 1, LastStatus: statusOverloaded}, want: false},
		"a key on 529 and the last on 429": {state: PoolState{Keys: 2, Usable: 0, OverloadedKeys: 1, LastStatus: http.StatusTooManyRequests}, want: true},
		"cooling on a quota status":        {state: PoolState{Keys: 1, Usable: 0, LastStatus: http.StatusTooManyRequests}, want: false},
		"no key configured":                {state: PoolState{Keys: 0, Usable: 0, LastStatus: statusOverloaded}, want: false},
		"no status recorded, all cooling":  {state: PoolState{Keys: 1, Usable: 0}, want: false},
	}
	for name, tc := range cases {
		if got := tc.state.Overloaded(); got != tc.want {
			t.Errorf("%s: Overloaded() = %v, want %v", name, got, tc.want)
		}
	}
}
