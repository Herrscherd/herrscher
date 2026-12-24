package mcpregistry

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func providerAnswering(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(status)
		if _, err := writer.Write([]byte(body)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func oauthRecordAt(tokenURL string) mcp.Record {
	record := oauthRecord("nettle")
	record.OAuth.TokenURL = tokenURL
	return record
}

func TestAProviderOutageMarksOnlyTheOAuthServerUnavailable(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	provider := providerAnswering(t, http.StatusServiceUnavailable, `{"error":"temporarily_unavailable"}`)
	dir := t.TempDir()
	stale := oauthflow.Tokens{AccessToken: "AT-stale", RefreshToken: "RT-kept", Expiry: time.Now().Add(-time.Minute)}
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), OAuthSlot("nettle"), stale); err != nil {
		t.Fatalf("Save: %v", err)
	}
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	local := mcp.Record{Name: "local", Transport: "stdio", Command: "local-mcp", Status: mcp.StatusConnected}
	if err := store.AddMCPServers([]mcp.Record{oauthRecordAt(provider.URL + "/token"), local}); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	keeper := NewKeeperWithClient(dir, providerClient(provider))
	servers, err := NewCatalog(store, keeper).Servers(t.Context(), Scope{})
	if err != nil {
		t.Fatalf("Servers with one provider down = %v, want the other servers kept", err)
	}
	if len(servers) != 1 || servers[0].Name != "local" {
		t.Fatalf("servers = %v, want only the local server", servers)
	}
	record, _ := store.FindMCPServer("nettle")
	if record.Status != mcp.StatusFailed || record.Cause != CauseOAuthUnavailable {
		t.Fatalf("nettle = status %q cause %q, want failed with %q", record.Status, record.Cause, CauseOAuthUnavailable)
	}
}

func TestAProviderThatRefusesWithoutAReasonAsksForASignInOnce(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	provider := providerAnswering(t, http.StatusForbidden, `<html>blocked</html>`)
	dir := t.TempDir()
	stale := oauthflow.Tokens{AccessToken: "AT-stale", RefreshToken: "RT-kept", Expiry: time.Now().Add(-time.Minute)}
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), OAuthSlot("nettle"), stale); err != nil {
		t.Fatalf("Save: %v", err)
	}
	keeper := NewKeeperWithClient(dir, providerClient(provider))
	_, err := resolveRecord(t.Context(), oauthRecordAt(provider.URL+"/token"), keeper, false)
	if !errors.Is(err, oauthflow.ErrNeedsSignIn) {
		t.Fatalf("first refusal = %v, want ErrNeedsSignIn", err)
	}
	if !NeedsSignIn(err) {
		t.Fatal("NeedsSignIn does not recognise the first refusal")
	}
}

func mcpProviderAccepting(t *testing.T, accepted string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	calls := new(atomic.Int32)
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/token" {
			calls.Add(1)
			writer.Header().Set("Content-Type", "application/json")
			if _, err := writer.Write([]byte(`{"access_token":"AT-renewed","refresh_token":"RT-renewed","expires_in":3600}`)); err != nil {
				t.Error(err)
			}
			return
		}
		if request.Header.Get("Authorization") != "Bearer "+accepted {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	return server, calls
}

func oauthRecordServedBy(provider *httptest.Server) mcp.Record {
	record := oauthRecordAt(provider.URL + "/token")
	record.URL = provider.URL + "/mcp"
	return record
}

func TestAFreshTokenTheServerRefusesIsRenewedOnce(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	provider, calls := mcpProviderAccepting(t, "AT-renewed")
	dir := t.TempDir()
	fresh := oauthflow.Tokens{AccessToken: "AT-rejected", RefreshToken: "RT-kept", Expiry: time.Now().Add(time.Hour)}
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), OAuthSlot("nettle"), fresh); err != nil {
		t.Fatalf("Save: %v", err)
	}
	server, err := resolveRecord(t.Context(), oauthRecordServedBy(provider), NewKeeperWithClient(dir, providerClient(provider)), false)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got := server.Headers["Authorization"]; got != "Bearer AT-renewed" {
		t.Fatalf("Authorization after the server refused the stored token = %q, want the renewed token", got)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("%d provider calls, want one renewal", got)
	}
}

func TestAStaleTokenTheServerRefusesIsRenewedOnlyOnce(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	provider, calls := mcpProviderAccepting(t, "AT-other")
	dir := t.TempDir()
	stale := oauthflow.Tokens{AccessToken: "AT-rejected", RefreshToken: "RT-kept", Expiry: time.Now().Add(-time.Minute)}
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), OAuthSlot("nettle"), stale); err != nil {
		t.Fatalf("Save: %v", err)
	}
	_, err := resolveRecord(t.Context(), oauthRecordServedBy(provider), NewKeeperWithClient(dir, providerClient(provider)), false)
	if !errors.Is(err, oauthflow.ErrNeedsSignIn) {
		t.Fatalf("Resolve with a stale token and a renewed token refused = %v, want ErrNeedsSignIn", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("%d provider calls, want one renewal", got)
	}
}

func TestRenewOfAServerRefusingTheRenewedTokenRenewsOnlyOnce(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	provider, calls := mcpProviderAccepting(t, "AT-other")
	dir := t.TempDir()
	fresh := oauthflow.Tokens{AccessToken: "AT-rejected", RefreshToken: "RT-kept", Expiry: time.Now().Add(time.Hour)}
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), OAuthSlot("nettle"), fresh); err != nil {
		t.Fatalf("Save: %v", err)
	}
	_, err := resolveRecord(t.Context(), oauthRecordServedBy(provider), NewKeeperWithClient(dir, providerClient(provider)), true)
	if !errors.Is(err, oauthflow.ErrNeedsSignIn) {
		t.Fatalf("Renew with a renewed token refused = %v, want ErrNeedsSignIn", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("%d provider calls, want one renewal", got)
	}
}

func TestAServerRefusingTheRenewedTokenAsksForASignInWithoutRenewingAgain(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	provider, calls := mcpProviderAccepting(t, "AT-other")
	dir := t.TempDir()
	fresh := oauthflow.Tokens{AccessToken: "AT-rejected", RefreshToken: "RT-kept", Expiry: time.Now().Add(time.Hour)}
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), OAuthSlot("nettle"), fresh); err != nil {
		t.Fatalf("Save: %v", err)
	}
	_, err := resolveRecord(t.Context(), oauthRecordServedBy(provider), NewKeeperWithClient(dir, providerClient(provider)), false)
	if !errors.Is(err, oauthflow.ErrNeedsSignIn) {
		t.Fatalf("Resolve with a renewed token refused = %v, want ErrNeedsSignIn", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("%d provider calls, want one renewal", got)
	}
}

func TestThreeConsecutiveRefusalsRenewOncePerResolveAndNeverLoop(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	provider, calls := mcpProviderAccepting(t, "AT-other")
	dir := t.TempDir()
	fresh := oauthflow.Tokens{AccessToken: "AT-rejected", RefreshToken: "RT-kept", Expiry: time.Now().Add(time.Hour)}
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), OAuthSlot("nettle"), fresh); err != nil {
		t.Fatalf("Save: %v", err)
	}
	keeper := NewKeeperWithClient(dir, providerClient(provider))
	for attempt := 1; attempt <= 3; attempt++ {
		_, err := resolveRecord(t.Context(), oauthRecordServedBy(provider), keeper, false)
		if !errors.Is(err, oauthflow.ErrNeedsSignIn) {
			t.Fatalf("resolve %d = %v, want ErrNeedsSignIn", attempt, err)
		}
		if got := calls.Load(); got != int32(attempt) {
			t.Fatalf("after resolve %d: %d provider calls, want %d: one renewal per call", attempt, got, attempt)
		}
	}
}

func TestAServerWhoseRenewedTokenIsRefusedIsLeftOutAsSignInExpired(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	provider, _ := mcpProviderAccepting(t, "AT-other")
	dir := t.TempDir()
	fresh := oauthflow.Tokens{AccessToken: "AT-rejected", RefreshToken: "RT-kept", Expiry: time.Now().Add(time.Hour)}
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), OAuthSlot("nettle"), fresh); err != nil {
		t.Fatalf("Save: %v", err)
	}
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddMCPServers([]mcp.Record{oauthRecordServedBy(provider)}); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	servers, err := NewCatalog(store, NewKeeperWithClient(dir, providerClient(provider))).Servers(t.Context(), Scope{})
	if err != nil {
		t.Fatalf("Servers = %v, want the refused server left out", err)
	}
	if len(servers) != 0 {
		t.Fatalf("servers = %v, want none: the server refuses the renewed token", servers)
	}
	record, _ := store.FindMCPServer("nettle")
	if record.Cause != CauseOAuthExpired {
		t.Fatalf("cause = %q, want %q", record.Cause, CauseOAuthExpired)
	}
}

const testRequestTimeout = 10 * time.Second

func providerClient(provider *httptest.Server) *http.Client {
	client := provider.Client()
	client.Timeout = testRequestTimeout
	return client
}
