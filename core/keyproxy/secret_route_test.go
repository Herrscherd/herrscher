package keyproxy

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/config"
)

const connectionSecret = "oauth-secret-connection-7c3d"

type bearerUpstream struct {
	mu      sync.Mutex
	headers []string
}

func (u *bearerUpstream) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	u.mu.Lock()
	u.headers = append(u.headers, request.Header.Get("Authorization"))
	u.mu.Unlock()
	writer.WriteHeader(http.StatusOK)
}

func (u *bearerUpstream) received() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.headers...)
}

func secretRouteTo(t *testing.T, server *httptest.Server) Route {
	t.Helper()
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return SecretRoute(target, AuthBearer, NewSecret("connection:work", connectionSecret))
}

func TestSecretRouteSendsTheSecretAsBearerAndNeverTheGrantToken(t *testing.T) {
	upstream := &bearerUpstream{}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	recorder := &recordedCalls{}
	proxy := openProxyRecorded(t, server.URL, config.ProviderKeys{}, slog.New(slog.DiscardHandler), recorder, relayKey)
	grant := mustGrant(t, proxy, secretRouteTo(t, server), leaseFor("tokkind:work", "session-1", contracts.LevelWrite, time.Hour))

	if status, _ := postCall(t, grant); status != http.StatusOK {
		t.Fatalf("call got %d, want 200", status)
	}
	got := upstream.received()
	if len(got) != 1 || got[0] != "Bearer "+connectionSecret {
		t.Fatalf("upstream Authorization = %q, want the connection secret as Bearer", got)
	}
	if strings.Contains(got[0], grant.Token) {
		t.Fatal("upstream received the grant token, want the secret only")
	}
}

func TestSecretRouteCallIsJournaledUnderTheConnectionWithoutTheSecret(t *testing.T) {
	upstream := &bearerUpstream{}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	recorder := &recordedCalls{}
	proxy := openProxyRecorded(t, server.URL, config.ProviderKeys{}, slog.New(slog.DiscardHandler), recorder, relayKey)
	grant := mustGrant(t, proxy, secretRouteTo(t, server), leaseFor("tokkind:work", "session-1", contracts.LevelWrite, time.Hour))
	postCall(t, grant)
	if err := proxy.Close(t.Context()); err != nil {
		t.Fatal(err)
	}

	calls := recorder.all()
	if len(calls) != 1 || calls[0].Connection != "tokkind:work" {
		t.Fatalf("calls = %+v, want one call under tokkind:work", calls)
	}
	body, err := json.Marshal(calls)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), connectionSecret) || strings.Contains(string(body), grant.Token) {
		t.Fatalf("journal = %s, must carry neither the secret nor the grant token", body)
	}
}

func TestSecretRouteGrantEndsWithItsConnectionRevocation(t *testing.T) {
	upstream := &bearerUpstream{}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	proxy := openProxyRecorded(t, server.URL, config.ProviderKeys{}, slog.New(slog.DiscardHandler), nil, relayKey)
	grant := mustGrant(t, proxy, secretRouteTo(t, server), leaseFor("tokkind:work", "session-1", contracts.LevelWrite, time.Hour))

	if ended := proxy.RevokeConnection("tokkind:work"); ended != 1 {
		t.Fatalf("RevokeConnection ended %d grants, want 1", ended)
	}
	if status, _ := postCall(t, grant); status != http.StatusUnauthorized {
		t.Fatalf("revoked grant got %d, want 401", status)
	}
	if got := upstream.received(); len(got) != 0 {
		t.Fatalf("revoked grant reached upstream %q", got)
	}
}
