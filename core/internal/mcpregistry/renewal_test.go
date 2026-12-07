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

	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func providerAnswering(t *testing.T, status int, body string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	calls := new(atomic.Int32)
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(status)
		_, _ = writer.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server, calls
}

func oauthRecordAt(name, tokenURL string) state.MCPServer {
	record := oauthRecord(name)
	record.OAuth.TokenURL = tokenURL
	return record
}

func TestAProviderOutageMarksOnlyTheOAuthServerUnavailable(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	provider, _ := providerAnswering(t, http.StatusServiceUnavailable, `{"error":"temporarily_unavailable"}`)
	dir := t.TempDir()
	stale := oauthflow.Tokens{AccessToken: "AT-stale", RefreshToken: "RT-kept", Expiry: time.Now().Add(-time.Minute)}
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), OAuthSlot("notion"), stale); err != nil {
		t.Fatalf("Save: %v", err)
	}
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	local := state.MCPServer{Name: "local", Transport: "stdio", Command: "local-mcp", Status: state.MCPConnected}
	if err := store.AddMCPServers([]state.MCPServer{oauthRecordAt("notion", provider.URL+"/token"), local}); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	keeper := NewKeeperWithClient(dir, provider.Client())
	servers, err := Servers(t.Context(), store, keeper, Scope{})
	if err != nil {
		t.Fatalf("Servers with one provider down = %v, want the other servers kept", err)
	}
	if len(servers) != 1 || servers[0].Name != "local" {
		t.Fatalf("servers = %v, want only the local server", servers)
	}
	record, _ := store.FindMCPServer("notion")
	if record.Status != state.MCPFailed || record.Cause != CauseOAuthUnavailable {
		t.Fatalf("notion = status %q cause %q, want failed with %q", record.Status, record.Cause, CauseOAuthUnavailable)
	}
}

func TestAForcedRenewalAsksTheProviderForANewTokenEvenWhenTheStoredOneIsFresh(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	provider, calls := providerAnswering(t, http.StatusOK, `{"access_token":"AT-renewed","refresh_token":"RT-renewed","expires_in":3600}`)
	dir := t.TempDir()
	fresh := oauthflow.Tokens{AccessToken: "AT-rejected", RefreshToken: "RT-kept", Expiry: time.Now().Add(time.Hour)}
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), OAuthSlot("notion"), fresh); err != nil {
		t.Fatalf("Save: %v", err)
	}
	record := oauthRecordAt("notion", provider.URL+"/token")
	server, err := ResolveRenewed(t.Context(), record, NewKeeperWithClient(dir, provider.Client()))
	if err != nil {
		t.Fatalf("ResolveRenewed: %v", err)
	}
	if got := server.Headers["Authorization"]; got != "Bearer AT-renewed" {
		t.Fatalf("Authorization after a forced renewal = %q, want the renewed token", got)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("%d provider calls, want one", got)
	}
}

func TestAProviderThatRefusesWithoutAReasonAsksForASignInOnce(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	provider, _ := providerAnswering(t, http.StatusForbidden, `<html>blocked</html>`)
	dir := t.TempDir()
	stale := oauthflow.Tokens{AccessToken: "AT-stale", RefreshToken: "RT-kept", Expiry: time.Now().Add(-time.Minute)}
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), OAuthSlot("notion"), stale); err != nil {
		t.Fatalf("Save: %v", err)
	}
	keeper := NewKeeperWithClient(dir, provider.Client())
	_, err := Resolve(t.Context(), oauthRecordAt("notion", provider.URL+"/token"), keeper)
	if !errors.Is(err, oauthflow.ErrNeedsSignIn) {
		t.Fatalf("first refusal = %v, want ErrNeedsSignIn", err)
	}
	if !NeedsSignIn(err) {
		t.Fatal("NeedsSignIn does not recognise the first refusal")
	}
}
