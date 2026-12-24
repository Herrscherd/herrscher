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

func silentProvider(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	calls := new(atomic.Int32)
	release := make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		select {
		case <-release:
		case <-request.Context().Done():
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	return server, calls
}

func TestALaunchWaitsAtMostItsBudgetForADeadProviderAndHoldsTheOutcome(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	provider, calls := silentProvider(t)
	dir := t.TempDir()
	stale := oauthflow.Tokens{AccessToken: "AT-stale", RefreshToken: "RT-kept", Expiry: time.Now().Add(-time.Minute)}
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), OAuthSlot("nettle"), stale); err != nil {
		t.Fatalf("Save: %v", err)
	}
	keeper := NewKeeperWithClient(dir, providerClient(provider))
	started := time.Now()
	_, err := resolveRecord(t.Context(), oauthRecordAt(provider.URL+"/token"), keeper, false)
	if !ProviderUnavailable(err) {
		t.Fatalf("first launch = %v, want ErrProviderUnavailable", err)
	}
	if elapsed := time.Since(started); elapsed > launchBudget+2*time.Second {
		t.Fatalf("first launch took %v, want at most %v", elapsed, launchBudget)
	}
	again := time.Now()
	_, err = resolveRecord(t.Context(), oauthRecordAt(provider.URL+"/token"), keeper, false)
	if !ProviderUnavailable(err) {
		t.Fatalf("second launch = %v, want ErrProviderUnavailable", err)
	}
	if elapsed := time.Since(again); elapsed > time.Second {
		t.Fatalf("second launch took %v, want the held outcome at once", elapsed)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("%d calls to the dead provider, want one: the held outcome must not ask it again", got)
	}
}

func TestAServerThatNeverAnswersItsProbeDoesNotHoldALaunchPastItsBudget(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	server, _ := silentProvider(t)
	dir := t.TempDir()
	fresh := oauthflow.Tokens{AccessToken: "AT-fresh", RefreshToken: "RT-kept", Expiry: time.Now().Add(time.Hour)}
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), OAuthSlot("nettle"), fresh); err != nil {
		t.Fatalf("Save: %v", err)
	}
	started := time.Now()
	resolved, err := resolveRecord(t.Context(), oauthRecordServedBy(server), NewKeeperWithClient(dir, providerClient(server)), false)
	if err != nil {
		t.Fatalf("Resolve with a silent server = %v, want the server launched with its token", err)
	}
	if elapsed := time.Since(started); elapsed > launchBudget+2*time.Second {
		t.Fatalf("Resolve took %v, want at most %v", elapsed, launchBudget)
	}
	if resolved.Headers["Authorization"] != "Bearer AT-fresh" {
		t.Fatalf("Authorization = %q, want the stored token", resolved.Headers["Authorization"])
	}
}

func TestAHeldOutcomeLeavesTheOtherServersOfTheRegistryAlone(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	provider, _ := silentProvider(t)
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
	servers, err := NewCatalog(store, NewKeeperWithClient(dir, providerClient(provider))).Servers(t.Context(), Scope{})
	if err != nil {
		t.Fatalf("Servers = %v, want the local server kept", err)
	}
	if len(servers) != 1 || servers[0].Name != "local" {
		t.Fatalf("servers = %v, want only the local server", servers)
	}
}
