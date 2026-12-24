package host

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type journalSpy struct {
	mu      sync.Mutex
	calls   []keyproxy.Call
	changed chan struct{}
}

func newJournalSpy() *journalSpy {
	return &journalSpy{changed: make(chan struct{}, 1)}
}

func (s *journalSpy) Record(call keyproxy.Call) {
	s.mu.Lock()
	s.calls = append(s.calls, call)
	s.mu.Unlock()
	select {
	case s.changed <- struct{}{}:
	default:
	}
}

func (s *journalSpy) all() []keyproxy.Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]keyproxy.Call(nil), s.calls...)
}

func (s *journalSpy) awaitCalls(t *testing.T, n int) []keyproxy.Call {
	t.Helper()
	awaitSignal(t, s.changed, "the journal recorded the expected calls", func() bool { return len(s.all()) >= n })
	return s.all()
}

func relayTestRoute(t *testing.T) keyproxy.Route {
	t.Helper()
	upstream, err := url.Parse("https://upstream.example")
	if err != nil {
		t.Fatal(err)
	}
	return keyproxy.Route{Upstream: upstream}
}

func relayTestProxy(t *testing.T, recorder keyproxy.Recorder) *keyproxy.Proxy {
	t.Helper()
	keys := &config.KeysConfig{Providers: map[string]config.ProviderKeys{
		backendfixture.Provider: {Sources: []config.KeySource{{Name: "main", Vault: "KEY_MAIN"}}},
	}}
	loader := keyproxy.Loader{Vault: func(_ context.Context, _ string) (string, error) { return "sk-main", nil }}
	proxy, err := keyproxy.Open(context.Background(), keys, loader, discardLogger(), recorder)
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

func grantRelayed(t *testing.T, proxy *keyproxy.Proxy, connID, session string) keyproxy.Grant {
	t.Helper()
	lease, err := relayLease(connID, relayOwner{Session: session, Person: state.LocalPersonID})
	if err != nil {
		t.Fatalf("relayLease: %v", err)
	}
	grant, err := proxy.Grant(relayTestRoute(t), lease)
	if err != nil {
		t.Fatalf("Grant: %v", err)
	}
	return grant
}

func TestRevokeByConnectionEndsOnlyItsGrants(t *testing.T) {
	proxy := relayTestProxy(t, nil)
	grantRelayed(t, proxy, "testbackend:work", "s1")
	grantRelayed(t, proxy, "testbackend:work", "s2")
	grantRelayed(t, proxy, "testbackend:other", "s1")
	relay := &relayHub{}
	relay.attach(proxy, nil)

	if ended := relay.Revoke("testbackend:work", ""); ended != 2 {
		t.Fatalf("revoke by connection ended %d grants, want 2", ended)
	}
	if again := relay.Revoke("testbackend:work", ""); again != 0 {
		t.Fatalf("second revoke ended %d grants, want 0", again)
	}
	if left := relay.Revoke("testbackend:other", ""); left != 1 {
		t.Fatalf("the other connection ended %d grants, want its 1 untouched", left)
	}
}

func TestRevokeBySessionEndsOnlyThatSessionsGrants(t *testing.T) {
	proxy := relayTestProxy(t, nil)
	grantRelayed(t, proxy, "testbackend:work", "s1")
	grantRelayed(t, proxy, "testbackend:other", "s1")
	grantRelayed(t, proxy, "testbackend:work", "s2")
	relay := &relayHub{}
	relay.attach(proxy, nil)

	if ended := relay.Revoke("", "s1"); ended != 2 {
		t.Fatalf("revoke by session ended %d grants, want 2", ended)
	}
	if kept := relay.Revoke("testbackend:work", "s2"); kept != 1 {
		t.Fatalf("session s2 kept %d grants, want 1", kept)
	}
}

func TestRemovingAConnectionThroughItsVerbEndsItsGrants(t *testing.T) {
	fx := isolateTokenTest(t)
	fx.declareWithToken(t, "testbackend:work")
	proxy := relayTestProxy(t, nil)
	grantRelayed(t, proxy, "testbackend:work", "s1")
	relay := &relayHub{}
	relay.attach(proxy, nil)
	reg := connectionTestRegistry(t, fx.store, fx.catalog, relay, nil)

	if _, err := reg.Dispatch(WithLocalOperator(t.Context()), []string{"connection", "remove", "testbackend:work"}); err != nil {
		t.Fatalf("connection remove: %v", err)
	}
	if left := relay.Revoke("testbackend:work", ""); left != 0 {
		t.Fatalf("after remove %d grants still live, want 0", left)
	}
}

func TestAReadOnlyLeaseRefusesAWriteAndTheJournalSaysWhy(t *testing.T) {
	spy := newJournalSpy()
	proxy := relayTestProxy(t, spy)
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)
	route := keyproxy.Route{Upstream: mustParseURL(t, upstream.URL)}
	grant, err := proxy.Grant(route, keyproxy.Lease{Connection: "testbackend:work", Session: "s1", Person: "ana", Level: contracts.LevelRead, TTL: relayLeaseTTL})
	if err != nil {
		t.Fatal(err)
	}

	if status := askProxy(t, grant.BaseURL, grant.Token); status != http.StatusForbidden {
		t.Fatalf("write with a read lease: status %d, want 403", status)
	}
	calls := spy.all()
	if len(calls) != 1 || calls[0].Outcome != keyproxy.OutcomeRefusedLevel || calls[0].Connection != "testbackend:work" {
		t.Fatalf("calls = %+v, want one refused-level call on testbackend:work", calls)
	}
}

func TestSpawnLeaseIsBoundToTheConnectionSessionAndPersonAtTheShareLevel(t *testing.T) {
	spy := newJournalSpy()
	proxy := relayTestProxy(t, spy)
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)
	getenv := func(name string) string {
		return map[string]string{EnvGatewayURL: upstream.URL + "/arbor", EnvGatewayToken: "nbx-secret-token"}[name]
	}
	entry := modelcatalog.Entry{ID: "neublox-banyan", Vendor: backendfixture.Kind, Route: contracts.RouteGateway}

	gateway := connectionGatewayPrefix + backendfixture.Kind
	store := shareTestStore(t, gateway)
	putShareTest(t, store, gateway, contracts.LevelWrite)
	env, _, err := spawnEnvVia(clitext.NewMessages(), entry, getenv, proxy, relayOwner{Session: "s1", Person: "ana", Shares: newShareLedger(store)})
	if err != nil {
		t.Fatalf("spawnEnvVia: %v", err)
	}
	if status := askProxy(t, env[backendfixture.BaseURLEnv], env[backendfixture.GatewayKeyEnv]); status != http.StatusOK {
		t.Fatalf("spawn call: status %d, want 200", status)
	}
	calls := spy.awaitCalls(t, 1)
	if len(calls) != 1 {
		t.Fatalf("calls = %+v, want one call", calls)
	}
	call := calls[0]
	if call.Connection != connectionGatewayPrefix+backendfixture.Kind || call.Session != "s1" || call.Person != "ana" || call.Level != contracts.LevelWrite {
		t.Fatalf("call = %+v, want gateway connection, session s1, person ana, level écrire", call)
	}
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestProviderKeyCallsBelongToTheProviderConnection(t *testing.T) {
	root, _ := profileRoot(t)
	proxy := relayTestProxy(t, newJournalSpy())
	req := BackendRequest{AccountRoot: root, Keys: proxy, Session: "s1", Person: state.LocalPersonID}

	if _, _, err := sessionEnv(context.Background(), clitext.NewMessages(), req, backendfixture.Kind, modelRoute{}); err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}

	if ended := proxy.RevokeConnection("testbackend:work"); ended != 0 {
		t.Fatalf("account connection held %d grants, want none", ended)
	}
	if ended := proxy.RevokeConnection(connection.ProviderID(backendfixture.Provider)); ended != 1 {
		t.Fatalf("provider connection held %d grants, want 1", ended)
	}
}

func TestDeclaredConnectionKeyCallsBelongToTheDeclaredConnection(t *testing.T) {
	fx := isolateTokenTest(t)
	const declared = "testbackend:key-1"
	fx.declareWithToken(t, declared)
	root, _ := profileRoot(t)
	proxy := relayTestProxy(t, newJournalSpy())
	req := BackendRequest{AccountRoot: root, Keys: proxy, Session: "s1", Person: state.LocalPersonID, Connection: declared}

	if _, _, err := sessionEnv(WithLocalOperator(t.Context()), clitext.NewMessages(), req, backendfixture.Kind, modelRoute{}); err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}

	if ended := proxy.RevokeConnection(connection.ProviderID(backendfixture.Provider)); ended != 0 {
		t.Fatalf("provider connection held %d grants, want none", ended)
	}
	if ended := proxy.RevokeConnection(declared); ended != 1 {
		t.Fatalf("declared connection held %d grants, want 1", ended)
	}
}
