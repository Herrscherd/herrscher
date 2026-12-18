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
	oauthBubbleBase    = "https://nettle.provider.test"
	testRequestTimeout = 10 * time.Second
)

func providerClient(provider *httptest.Server) *http.Client {
	client := provider.Client()
	client.Timeout = testRequestTimeout
	return client
}

type inProcessProvider struct {
	handler http.Handler
}

func (p inProcessProvider) RoundTrip(request *http.Request) (*http.Response, error) {
	recorder := httptest.NewRecorder()
	served := make(chan error, 1)
	go func() {
		p.handler.ServeHTTP(recorder, request)
		served <- closeRequestBody(request)
	}()
	select {
	case err := <-served:
		if err != nil {
			return nil, err
		}
		response := recorder.Result()
		response.Request = request
		return response, nil
	case <-request.Context().Done():
		return nil, request.Context().Err()
	}
}

func closeRequestBody(request *http.Request) error {
	if request.Body == nil {
		return nil
	}
	return request.Body.Close()
}

func inProcessClient(handler http.Handler) *http.Client {
	return &http.Client{Transport: inProcessProvider{handler: handler}, Timeout: testRequestTimeout}
}

func oauthProviderHandler(accepted string, report func(args ...any)) (http.Handler, *atomic.Int32) {
	tokenCalls := new(atomic.Int32)
	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/token" {
			tokenCalls.Add(1)
			writer.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(writer).Encode(map[string]any{"access_token": "AT-renewed", "refresh_token": "RT-renewed", "expires_in": 3600}); err != nil {
				report(err)
			}
			return
		}
		if request.Header.Get("Authorization") != "Bearer "+accepted {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		writer.WriteHeader(http.StatusOK)
	})
	return handler, tokenCalls
}

func oauthProviderServing(t *testing.T, accepted string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	handler, tokenCalls := oauthProviderHandler(accepted, t.Error)
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	return server, tokenCalls
}

func oauthServerAt(provider *httptest.Server) state.MCPServer {
	return oauthServerOn(provider.URL)
}

func oauthServerOn(base string) state.MCPServer {
	return state.MCPServer{
		Name:      oauthTestServer,
		Transport: "http",
		URL:       base + "/mcp",
		Status:    state.MCPConnected,
		OAuth: &state.MCPOAuth{
			AuthURL:  base + "/authorize",
			TokenURL: base + "/token",
			ClientID: "client-1",
			Resource: base + "/mcp",
		},
	}
}

func restartAgainstProvider(t *testing.T, client *http.Client, probed *[]string) (*state.State, error) {
	t.Helper()
	useVaultState(t)
	dir := vault.DefaultDir()
	fresh := oauthflow.Tokens{AccessToken: "AT-rejected", RefreshToken: "RT-kept", Expiry: time.Now().Add(time.Hour)}
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), mcpregistry.OAuthSlot(oauthTestServer), fresh); err != nil {
		t.Fatalf("Save tokens: %v", err)
	}
	path := filepath.Join(t.TempDir(), "state.json")
	store := state.NewState(path)
	if err := store.AddMCPServers([]state.MCPServer{oauthServerOn(oauthBubbleBase)}); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	probe := func(_ context.Context, server agent.MCPServer) mcpweight.Result {
		if probed != nil {
			*probed = append(*probed, server.Headers["Authorization"])
		}
		return mcpweight.Result{Measured: true}
	}
	cmds := make(map[string]contracts.Cmd)
	verbs := mustCmds(mcpRegistryVerbs(clitext.NewMessages(), func() i18n.Language { return i18n.English }, store, probe, nil, nil, mcpregistry.NewKeeperWithClient(dir, client), newSignInWaits()))
	for index := range verbs {
		cmd := &verbs[index]
		cmds[cmd.Path[1]] = *cmd
	}
	_, err := runMCP(t, cmds, "restart", map[string]string{paramName: oauthTestServer})
	return store, err
}

func TestRestartOfAnOAuthServerThatRefusesEvenARenewedTokenSaysItsSignInExpired(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		handler, tokenCalls := oauthProviderHandler("AT-someone-else", t.Error)
		store, err := restartAgainstProvider(t, inProcessClient(handler), nil)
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
	synctest.Test(t, func(t *testing.T) {
		handler, tokenCalls := oauthProviderHandler("AT-renewed", t.Error)
		var probed []string
		store, err := restartAgainstProvider(t, inProcessClient(handler), &probed)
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
