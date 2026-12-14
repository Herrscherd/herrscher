package keyproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/config"
)

const relayKey = "sk-live-relay-secret"

type fakeClock struct {
	mu sync.Mutex
	at time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{at: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

func setClock(proxy *Proxy, clock *fakeClock) {
	proxy.mu.Lock()
	defer proxy.mu.Unlock()
	proxy.now = clock.now
}

type recordedCalls struct {
	mu    sync.Mutex
	calls []Call
}

func (r *recordedCalls) Record(call Call) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, call)
}

func (r *recordedCalls) all() []Call {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Call(nil), r.calls...)
}

func leaseFor(connection, session string, level contracts.Level, ttl time.Duration) Lease {
	return Lease{Connection: connection, Session: session, Person: "person-1", Level: level, TTL: ttl}
}

func mustGrant(t *testing.T, proxy *Proxy, route Route, lease Lease) Grant {
	t.Helper()
	grant, err := proxy.Grant(route, lease)
	if err != nil {
		t.Fatal(err)
	}
	return grant
}

func postCall(t *testing.T, grant Grant) (int, string) {
	t.Helper()
	return post(t, grant, `{}`)
}

func TestGrantRefusesInvalidLease(t *testing.T) {
	upstream := &stubUpstream{respond: func(string) (int, string) { return http.StatusOK, "" }}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	proxy := openProxy(t, server.URL, config.ProviderKeys{}, relayKey)
	route, _ := proxy.Provider(testPool)

	cases := map[string]Lease{
		"blank connection": {Session: "s", Level: contracts.LevelWrite, TTL: time.Hour},
		"zero ttl":         {Connection: "provider:arbor", Level: contracts.LevelWrite},
		"unknown level":    {Connection: "provider:arbor", Level: "bogus", TTL: time.Hour},
	}
	for name, lease := range cases {
		if _, err := proxy.Grant(route, lease); err == nil {
			t.Fatalf("%s: Grant accepted the lease", name)
		}
	}
	if _, err := proxy.Grant(route, Lease{Connection: "provider:arbor", Level: "bogus", TTL: time.Hour}); !errors.Is(err, ErrLeaseLevel) {
		t.Fatalf("unknown level error %v, want ErrLeaseLevel", err)
	}
}

func TestExpiredTokenIsRefusedWithoutUpstreamCall(t *testing.T) {
	upstream := &stubUpstream{respond: func(string) (int, string) { return http.StatusOK, "" }}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	proxy := openProxy(t, server.URL, config.ProviderKeys{}, relayKey)
	clock := newFakeClock()
	setClock(proxy, clock)
	route, _ := proxy.Provider(testPool)
	grant, err := proxy.Grant(route, leaseFor("provider:"+testPool, "session-1", contracts.LevelWrite, time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	clock.advance(3 * time.Minute)
	status, body := postCall(t, grant)

	if status != http.StatusUnauthorized || !strings.Contains(body, "expired") {
		t.Fatalf("got %d %q, want 401 naming the expiry", status, body)
	}
	if got := upstream.calls(); len(got) != 0 {
		t.Fatalf("upstream saw %v, want none", got)
	}
}

func TestAdmittedCallSlidesExpiry(t *testing.T) {
	upstream := &stubUpstream{respond: func(string) (int, string) { return http.StatusOK, "" }}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	proxy := openProxy(t, server.URL, config.ProviderKeys{}, relayKey)
	clock := newFakeClock()
	setClock(proxy, clock)
	route, _ := proxy.Provider(testPool)
	grant, err := proxy.Grant(route, leaseFor("provider:"+testPool, "session-1", contracts.LevelWrite, time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	for step := range 3 {
		clock.advance(50 * time.Second)
		if status, body := postCall(t, grant); status != http.StatusOK {
			t.Fatalf("call %d at step %d: got %d %q, want 200 while sliding", step, step, status, body)
		}
	}
	clock.advance(2 * time.Minute)
	if status, _ := postCall(t, grant); status != http.StatusUnauthorized {
		t.Fatalf("status %d after an idle gap longer than the ttl, want 401", status)
	}
}

func TestRenewSessionExtendsLiveGrants(t *testing.T) {
	upstream := &stubUpstream{respond: func(string) (int, string) { return http.StatusOK, "" }}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	proxy := openProxy(t, server.URL, config.ProviderKeys{}, relayKey)
	clock := newFakeClock()
	setClock(proxy, clock)
	route, _ := proxy.Provider(testPool)
	grant, err := proxy.Grant(route, leaseFor("provider:"+testPool, "session-1", contracts.LevelWrite, time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	clock.advance(50 * time.Second)
	if renewed := proxy.RenewSession("session-1"); renewed != 1 {
		t.Fatalf("RenewSession renewed %d grants, want 1", renewed)
	}
	clock.advance(50 * time.Second)

	if status, body := postCall(t, grant); status != http.StatusOK {
		t.Fatalf("got %d %q after renewal, want 200", status, body)
	}
	if renewed := proxy.RenewSession("unknown-session"); renewed != 0 {
		t.Fatalf("RenewSession on an unknown session renewed %d", renewed)
	}
}

func TestRevokeSessionEndsOnlyThatSession(t *testing.T) {
	upstream := &stubUpstream{respond: func(string) (int, string) { return http.StatusOK, "" }}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	proxy := openProxy(t, server.URL, config.ProviderKeys{}, relayKey)
	route, _ := proxy.Provider(testPool)
	first := mustGrant(t, proxy, route, leaseFor("provider:"+testPool, "session-1", contracts.LevelWrite, time.Hour))
	second := mustGrant(t, proxy, route, leaseFor("provider:"+testPool, "session-2", contracts.LevelWrite, time.Hour))

	if ended := proxy.RevokeSession("session-1"); ended != 1 {
		t.Fatalf("RevokeSession ended %d grants, want 1", ended)
	}

	if status, body := postCall(t, first); status != http.StatusUnauthorized || !strings.Contains(body, "revoked") {
		t.Fatalf("revoked session got %d %q, want 401 naming the revocation", status, body)
	}
	if status, _ := postCall(t, second); status != http.StatusOK {
		t.Fatalf("other session got %d, want 200", status)
	}
}

func TestRevokeConnectionAndLeaseEndTheirGrants(t *testing.T) {
	upstream := &stubUpstream{respond: func(string) (int, string) { return http.StatusOK, "" }}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	proxy := openProxy(t, server.URL, config.ProviderKeys{}, relayKey)
	route, _ := proxy.Provider(testPool)
	connection := "provider:" + testPool
	inSession := mustGrant(t, proxy, route, leaseFor(connection, "session-1", contracts.LevelWrite, time.Hour))
	elsewhere := mustGrant(t, proxy, route, leaseFor(connection, "session-2", contracts.LevelWrite, time.Hour))
	other := mustGrant(t, proxy, route, leaseFor("provider:other", "session-1", contracts.LevelWrite, time.Hour))

	if ended := proxy.RevokeLease(connection, "session-1"); ended != 1 {
		t.Fatalf("RevokeLease with a session ended %d, want 1", ended)
	}
	if ended := proxy.RevokeConnection(connection); ended != 1 {
		t.Fatalf("RevokeConnection ended %d, want the remaining grant only", ended)
	}
	if status, _ := postCall(t, inSession); status != http.StatusUnauthorized {
		t.Fatalf("connection-revoked grant got %d, want 401", status)
	}
	if status, _ := postCall(t, elsewhere); status != http.StatusUnauthorized {
		t.Fatalf("connection-revoked grant of another session got %d, want 401", status)
	}
	if status, _ := postCall(t, other); status != http.StatusOK {
		t.Fatalf("grant of another connection got %d, want 200", status)
	}
}

func TestLevelRefusalNamesConnectionAndLevels(t *testing.T) {
	upstream := &stubUpstream{respond: func(string) (int, string) { return http.StatusOK, "" }}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	proxy := openProxy(t, server.URL, config.ProviderKeys{}, relayKey)
	grant := grantWith(t, proxy, testLease(contracts.LevelRead))

	status, body := postCall(t, grant)

	if status != http.StatusForbidden {
		t.Fatalf("POST with a read lease got %d, want 403", status)
	}
	for _, want := range []string{"provider:" + testPool, string(contracts.LevelRead), string(contracts.LevelWrite)} {
		if !strings.Contains(body, want) {
			t.Fatalf("refusal %q does not name %q", body, want)
		}
	}
	if got := upstream.calls(); len(got) != 0 {
		t.Fatalf("upstream saw %v, want none", got)
	}

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, grant.BaseURL+"/v1/models", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Api-Key", grant.Token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET with a read lease got %d, want 200", response.StatusCode)
	}
}

func TestEveryCallIsRecordedWithItsOutcome(t *testing.T) {
	upstream := &stubUpstream{respond: func(string) (int, string) { return http.StatusOK, "" }}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	recorder := &recordedCalls{}
	proxy := openProxyRecorded(t, server.URL, config.ProviderKeys{}, slog.New(slog.DiscardHandler), recorder, relayKey)
	clock := newFakeClock()
	setClock(proxy, clock)
	route, _ := proxy.Provider(testPool)
	connection := "provider:" + testPool

	admitted := mustGrant(t, proxy, route, leaseFor(connection, "session-1", contracts.LevelWrite, time.Hour))
	readOnly := mustGrant(t, proxy, route, leaseFor(connection, "session-2", contracts.LevelRead, time.Hour))
	revoked := mustGrant(t, proxy, route, leaseFor(connection, "session-3", contracts.LevelWrite, time.Hour))
	expiring := mustGrant(t, proxy, route, leaseFor(connection, "session-4", contracts.LevelWrite, time.Minute))
	proxy.Revoke(revoked.Token)
	clock.advance(2 * time.Minute)

	postCall(t, admitted)
	postCall(t, readOnly)
	postCall(t, revoked)
	postCall(t, expiring)
	if err := proxy.Close(t.Context()); err != nil {
		t.Fatal(err)
	}

	calls := recorder.all()
	want := []struct {
		session string
		outcome Outcome
		status  int
		level   contracts.Level
	}{
		{"session-1", OutcomeDone, http.StatusOK, contracts.LevelWrite},
		{"session-2", OutcomeRefusedLevel, http.StatusForbidden, contracts.LevelWrite},
		{"session-3", OutcomeRevoked, http.StatusUnauthorized, contracts.LevelWrite},
		{"session-4", OutcomeExpired, http.StatusUnauthorized, contracts.LevelWrite},
	}
	if len(calls) != len(want) {
		t.Fatalf("recorded %d calls, want %d: %+v", len(calls), len(want), calls)
	}
	for index, expected := range want {
		call := calls[index]
		if call.Session != expected.session || call.Outcome != expected.outcome || call.Status != expected.status || call.Level != expected.level {
			t.Fatalf("call %d = %+v, want session %s outcome %s status %d level %s", index, call, expected.session, expected.outcome, expected.status, expected.level)
		}
		if call.Connection != connection || call.Person != "person-1" || call.Method != http.MethodPost || call.Path != "/v1/messages" {
			t.Fatalf("call %d lost its identity: %+v", index, call)
		}
	}
}

func TestOverlongPathIsRecordedTruncated(t *testing.T) {
	upstream := &stubUpstream{respond: func(string) (int, string) { return http.StatusOK, "" }}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	recorder := &recordedCalls{}
	proxy := openProxyRecorded(t, server.URL, config.ProviderKeys{}, slog.New(slog.DiscardHandler), recorder, relayKey)
	admitted := grantWith(t, proxy, testLease(contracts.LevelWrite))

	status, _ := postAt(t, admitted, "/v1/"+strings.Repeat("%3C", 200_000), `{}`)
	if err := proxy.Close(t.Context()); err != nil {
		t.Fatal(err)
	}

	calls := recorder.all()
	if len(calls) != 1 {
		t.Fatalf("recorded %d calls, want 1", len(calls))
	}
	call := calls[0]
	if status != http.StatusOK || call.Outcome != OutcomeDone || call.Status != http.StatusOK {
		t.Fatalf("status %d, call %+v: the admitted call must be relayed and recorded as done", status, call)
	}
	if !call.FieldsCut || len(call.Path) != maxCallField {
		t.Fatalf("path of %d bytes, fieldsCut %t: want a path cut to %d bytes marked fieldsCut", len(call.Path), call.FieldsCut, maxCallField)
	}
}

func sendCustom(t *testing.T, grant Grant, method, path string) int {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, grant.BaseURL+path, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Api-Key", grant.Token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	return response.StatusCode
}

func TestOverlongMethodIsRecordedCutAndMarked(t *testing.T) {
	upstream := &stubUpstream{respond: func(string) (int, string) { return http.StatusOK, "" }}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	recorder := &recordedCalls{}
	proxy := openProxyRecorded(t, server.URL, config.ProviderKeys{}, slog.New(slog.DiscardHandler), recorder, relayKey)
	admitted := grantWith(t, proxy, testLease(contracts.LevelWrite))

	status := sendCustom(t, admitted, strings.Repeat("M", 2000), "/v1/messages")
	if err := proxy.Close(t.Context()); err != nil {
		t.Fatal(err)
	}

	calls := recorder.all()
	if len(calls) != 1 {
		t.Fatalf("recorded %d calls, want 1", len(calls))
	}
	call := calls[0]
	if status != http.StatusOK || call.Outcome != OutcomeDone {
		t.Fatalf("status %d, call %+v: the admitted call must be relayed and recorded as done", status, call)
	}
	if len(call.Method) != maxCallField || !call.FieldsCut {
		t.Fatalf("method of %d bytes, fieldsCut %t: want a method cut to %d bytes marked fieldsCut", len(call.Method), call.FieldsCut, maxCallField)
	}
	if call.Path != "/v1/messages" {
		t.Fatalf("path %q, want the short path untouched", call.Path)
	}
}

func TestLongPathCutsOnCharacterBoundary(t *testing.T) {
	upstream := &stubUpstream{respond: func(string) (int, string) { return http.StatusOK, "" }}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	recorder := &recordedCalls{}
	proxy := openProxyRecorded(t, server.URL, config.ProviderKeys{}, slog.New(slog.DiscardHandler), recorder, relayKey)
	admitted := grantWith(t, proxy, testLease(contracts.LevelWrite))

	postAt(t, admitted, "/ab"+strings.Repeat("é", 1000), `{}`)
	if err := proxy.Close(t.Context()); err != nil {
		t.Fatal(err)
	}

	calls := recorder.all()
	if len(calls) != 1 {
		t.Fatalf("recorded %d calls, want 1", len(calls))
	}
	call := calls[0]
	wantPath := "/ab" + strings.Repeat("é", 510)
	if call.Path != wantPath || len(call.Path) != 1023 || !utf8.ValidString(call.Path) || !call.FieldsCut {
		t.Fatalf("path of %d bytes %q, fieldsCut %t: want the 1023-byte valid prefix %q marked fieldsCut", len(call.Path), call.Path, call.FieldsCut, wantPath)
	}
}

func TestRefusedCallWithLongPathIsRecordedCutAndMarked(t *testing.T) {
	upstream := &stubUpstream{respond: func(string) (int, string) { return http.StatusOK, "" }}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	recorder := &recordedCalls{}
	proxy := openProxyRecorded(t, server.URL, config.ProviderKeys{}, slog.New(slog.DiscardHandler), recorder, relayKey)
	clock := newFakeClock()
	setClock(proxy, clock)
	expiring := grantWith(t, proxy, Lease{Connection: "provider:" + testPool, Session: "session-1", Person: "person-1", Level: contracts.LevelWrite, TTL: time.Minute})
	clock.advance(2 * time.Minute)

	status, _ := postAt(t, expiring, "/v1/"+strings.Repeat("p", 2000), `{}`)
	if err := proxy.Close(t.Context()); err != nil {
		t.Fatal(err)
	}

	calls := recorder.all()
	if len(calls) != 1 {
		t.Fatalf("recorded %d calls, want 1", len(calls))
	}
	call := calls[0]
	if status != http.StatusUnauthorized || call.Outcome != OutcomeExpired {
		t.Fatalf("status %d, call %+v: want a refused expired call", status, call)
	}
	if len(call.Path) != maxCallField || !call.FieldsCut {
		t.Fatalf("path of %d bytes, fieldsCut %t: want a refused path cut to %d bytes marked fieldsCut", len(call.Path), call.FieldsCut, maxCallField)
	}
}

func TestSecretNeverAppearsInCallsOrRefusals(t *testing.T) {
	upstream := &stubUpstream{respond: func(string) (int, string) { return http.StatusOK, "" }}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	recorder := &recordedCalls{}
	proxy := openProxyRecorded(t, server.URL, config.ProviderKeys{}, slog.New(slog.DiscardHandler), recorder, relayKey)
	route, _ := proxy.Provider(testPool)
	admitted := grantWith(t, proxy, testLease(contracts.LevelWrite))
	readOnly := mustGrant(t, proxy, route, leaseFor("provider:"+testPool, "session-2", contracts.LevelRead, time.Hour))
	revoked := mustGrant(t, proxy, route, leaseFor("provider:"+testPool, "session-3", contracts.LevelWrite, time.Hour))
	proxy.Revoke(revoked.Token)

	bodies := []string{}
	for _, grant := range []Grant{admitted, readOnly, revoked} {
		_, body := postCall(t, grant)
		bodies = append(bodies, body)
	}
	if err := proxy.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(recorder.all())
	if err != nil {
		t.Fatal(err)
	}

	for _, text := range append(bodies, string(encoded)) {
		for _, forbidden := range []string{relayKey, admitted.Token, readOnly.Token, revoked.Token} {
			if strings.Contains(text, forbidden) {
				t.Fatalf("output %q leaks %q", text, forbidden)
			}
		}
	}
}

func TestTombstonesAreBounded(t *testing.T) {
	proxy := &Proxy{}
	for index := range tombstoneLimit + 10 {
		proxy.bury(fmt.Sprintf("hsk_%d", index), &grant{}, OutcomeRevoked)
	}
	if len(proxy.tombs) != tombstoneLimit {
		t.Fatalf("kept %d tombstones, want %d", len(proxy.tombs), tombstoneLimit)
	}
	if _, found := proxy.tombstoneFor("hsk_0"); found {
		t.Fatal("the oldest tombstone survived the limit")
	}
	if _, found := proxy.tombstoneFor(fmt.Sprintf("hsk_%d", tombstoneLimit+9)); !found {
		t.Fatal("the newest tombstone was dropped")
	}
}

func TestLapsedGrantRevivesOnRenewalAndOtherSessionsLeaveItAlone(t *testing.T) {
	upstream := &stubUpstream{respond: func(string) (int, string) { return http.StatusOK, "" }}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	proxy := openProxy(t, server.URL, config.ProviderKeys{}, relayKey)
	clock := newFakeClock()
	setClock(proxy, clock)
	route, _ := proxy.Provider(testPool)
	idle := mustGrant(t, proxy, route, leaseFor("provider:"+testPool, "idle", contracts.LevelWrite, time.Minute))
	busy := mustGrant(t, proxy, route, leaseFor("provider:"+testPool, "busy", contracts.LevelWrite, time.Hour))

	clock.advance(5 * time.Minute)
	if status, _ := postCall(t, busy); status != http.StatusOK {
		t.Fatalf("busy session call: status %d, want 200", status)
	}
	if status, _ := postCall(t, idle); status != http.StatusUnauthorized {
		t.Fatalf("idle session call past its deadline: status %d, want 401", status)
	}
	if renewed := proxy.RenewSession("idle"); renewed != 1 {
		t.Fatalf("RenewSession renewed %d grants of the idle session, want 1", renewed)
	}

	if status, body := postCall(t, idle); status != http.StatusOK {
		t.Fatalf("idle session call after its next turn: got %d %q, want 200", status, body)
	}
}
