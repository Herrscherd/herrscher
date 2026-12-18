package host

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	oauthTestServer    = "nettle"
	testRequestTimeout = 10 * time.Second
)

func providerClient(provider *httptest.Server) *http.Client {
	client := provider.Client()
	client.Timeout = testRequestTimeout
	return client
}

func oauthProviderServing(t *testing.T, accepted string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	tokenCalls := new(atomic.Int32)
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/token" {
			tokenCalls.Add(1)
			writer.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(writer).Encode(map[string]any{"access_token": "AT-renewed", "refresh_token": "RT-renewed", "expires_in": 3600}); err != nil {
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
	return server, tokenCalls
}

func oauthServerAt(provider *httptest.Server) state.MCPServer {
	return state.MCPServer{
		Name:      oauthTestServer,
		Transport: "http",
		URL:       provider.URL + "/mcp",
		Status:    state.MCPConnected,
		OAuth: &state.MCPOAuth{
			AuthURL:  provider.URL + "/authorize",
			TokenURL: provider.URL + "/token",
			ClientID: "client-1",
			Resource: provider.URL + "/mcp",
		},
	}
}

func inProviderBubble(t *testing.T, provider *httptest.Server, body func(t *testing.T)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		defer provider.Client().CloseIdleConnections()
		body(t)
	})
}

func restartAgainstProvider(t *testing.T, provider *httptest.Server, probed *[]string) (*state.State, error) {
	t.Helper()
	useVaultState(t)
	dir := vault.DefaultDir()
	fresh := oauthflow.Tokens{AccessToken: "AT-rejected", RefreshToken: "RT-kept", Expiry: time.Now().Add(time.Hour)}
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), mcpregistry.OAuthSlot(oauthTestServer), fresh); err != nil {
		t.Fatalf("Save tokens: %v", err)
	}
	path := filepath.Join(t.TempDir(), "state.json")
	store := state.NewState(path)
	if err := store.AddMCPServers([]state.MCPServer{oauthServerAt(provider)}); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	probe := func(_ context.Context, server agent.MCPServer) mcpweight.Result {
		if probed != nil {
			*probed = append(*probed, server.Headers["Authorization"])
		}
		return mcpweight.Result{Measured: true}
	}
	cmds := make(map[string]contracts.Cmd)
	verbs := mustCmds(mcpRegistryVerbs(clitext.NewMessages(), func() i18n.Language { return i18n.English }, store, probe, nil, nil, mcpregistry.NewKeeperWithClient(dir, providerClient(provider)), newSignInWaits()))
	for index := range verbs {
		cmd := &verbs[index]
		cmds[cmd.Path[1]] = *cmd
	}
	_, err := runMCP(t, cmds, "restart", map[string]string{paramName: oauthTestServer})
	return store, err
}

func TestRestartOfAnOAuthServerThatRefusesEvenARenewedTokenSaysItsSignInExpired(t *testing.T) {
	provider, tokenCalls := oauthProviderServing(t, "AT-someone-else")
	inProviderBubble(t, provider, func(t *testing.T) {
		t.Helper()
		store, err := restartAgainstProvider(t, provider, nil)
		if err == nil {
			t.Fatal("restart succeeded against a server that refuses the renewed token")
		}
		record, _ := store.FindMCPServer(oauthTestServer)
		if record.Cause != mcpregistry.CauseOAuthExpired {
			t.Fatalf("cause after the refusal = %q, want %q", record.Cause, mcpregistry.CauseOAuthExpired)
		}
		if got := tokenCalls.Load(); got != 1 {
			t.Fatalf("%d token renewals, want exactly one", got)
		}
	})
}

func TestRestartRenewsARefusedTokenOnceAndProbesWithTheRenewedOne(t *testing.T) {
	provider, tokenCalls := oauthProviderServing(t, "AT-renewed")
	inProviderBubble(t, provider, func(t *testing.T) {
		t.Helper()
		var probed []string
		store, err := restartAgainstProvider(t, provider, &probed)
		if err != nil {
			t.Fatalf("restart after a renewal the server accepts: %v", err)
		}
		if len(probed) != 1 || probed[0] != "Bearer AT-renewed" {
			t.Fatalf("probes = %q, want one probe with the renewed token", probed)
		}
		if got := tokenCalls.Load(); got != 1 {
			t.Fatalf("%d token renewals, want one", got)
		}
		if record, _ := store.FindMCPServer(oauthTestServer); record.Status != state.MCPConnected {
			t.Fatalf("status after the accepted restart = %q, want connected", record.Status)
		}
	})
}
