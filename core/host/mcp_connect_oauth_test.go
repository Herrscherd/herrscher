package host

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcpauth"
	"github.com/Herrscherd/herrscher/core/internal/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

func connectProvider(t *testing.T) *httptest.Server {
	t.Helper()
	var provider *httptest.Server
	provider = httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch {
		case strings.HasPrefix(request.URL.Path, "/.well-known/oauth-protected-resource"):
			connectReply(t, writer, http.StatusOK, map[string]any{"resource": provider.URL + "/mcp", "authorization_servers": []string{provider.URL}})
		case request.URL.Path == "/.well-known/oauth-authorization-server":
			connectReply(t, writer, http.StatusOK, map[string]any{
				"authorization_endpoint":           provider.URL + "/authorize",
				"token_endpoint":                   provider.URL + "/token",
				"registration_endpoint":            provider.URL + "/register",
				"code_challenge_methods_supported": []string{"S256"},
			})
		case request.URL.Path == "/register":
			connectReply(t, writer, http.StatusCreated, map[string]any{"client_id": "client-7"})
		case request.URL.Path == "/token":
			connectReply(t, writer, http.StatusOK, map[string]any{"access_token": "AT-connected", "refresh_token": "RT-connected", "expires_in": 3600})
		default:
			writer.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(provider.Close)
	return provider
}

func connectReply(t *testing.T, writer http.ResponseWriter, status int, payload any) {
	t.Helper()
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	if err := json.NewEncoder(writer).Encode(payload); err != nil {
		t.Error(err)
	}
}

func browserReturnsFromTheProvider(t *testing.T, authURL string) {
	t.Helper()
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Errorf("authorization URL: %v", err)
		return
	}
	query := parsed.Query()
	redirect := query.Get("redirect_uri") + "?" + url.Values{"code": {"CODE-1"}, "state": {query.Get("state")}}.Encode()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, redirect, http.NoBody)
	if err != nil {
		t.Errorf("callback request: %v", err)
		return
	}
	response, err := (&http.Client{}).Do(request)
	if err != nil {
		t.Errorf("callback: %v", err)
		return
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	if response.StatusCode != http.StatusOK {
		t.Errorf("callback status = %d, want %d", response.StatusCode, http.StatusOK)
	}
}

func TestConnectRunsTheSignInAgainstTheProviderAndLeavesTheServerConnected(t *testing.T) {
	useVaultState(t)
	provider := connectProvider(t)
	dir := vault.DefaultDir()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddMCPServers([]state.MCPServer{{Name: oauthTestServer, Transport: "http", URL: provider.URL + "/mcp", Status: state.MCPPending}}); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	var linked, probed []string
	registry := mcpRegistry{
		cliMessages: clitext.NewMessages(),
		lang:        func() i18n.Language { return i18n.English },
		store:       store,
		probe: func(_ context.Context, server agent.MCPServer) mcpweight.Result {
			probed = append(probed, server.Headers["Authorization"])
			return mcpweight.Result{Measured: true}
		},
		keeper:  mcpregistry.NewKeeperWithClient(dir, providerClient(provider)),
		signIn:  new(oauthflow.Gate),
		signIns: newSignInWaits(),
		linkTo: func(authURL string) {
			linked = append(linked, authURL)
			browserReturnsFromTheProvider(t, authURL)
		},
	}
	woken := registry.signIns.watch(state.LocalPersonID)
	cmds := map[string]contracts.Cmd{verbMCPConnect: mustCmd(registry.connectVerb())}
	if _, err := runMCP(t, cmds, verbMCPConnect, map[string]string{paramName: oauthTestServer}); err != nil {
		t.Fatalf("connect: %v", err)
	}
	assertWoken(t, woken)
	if len(linked) != 1 {
		t.Fatalf("%d authorization links handed to the operator, want one", len(linked))
	}
	if !strings.Contains(linked[0], "code_challenge_method=S256") || !strings.Contains(linked[0], "client_id=client-7") {
		t.Fatalf("authorization link = %q, want PKCE S256 and the registered client", linked[0])
	}
	record, ok := store.FindMCPServer(oauthTestServer)
	if !ok {
		t.Fatal("the server vanished from the registry")
	}
	if record.Status != state.MCPConnected {
		t.Fatalf("status after connect = %q, want connected", record.Status)
	}
	if record.OAuth == nil || record.OAuth.ClientID != "client-7" || record.OAuth.TokenURL != provider.URL+"/token" {
		t.Fatalf("stored OAuth = %+v, want the discovered endpoints and the registered client", record.OAuth)
	}
	if record.Owner != state.LocalPersonID {
		t.Fatalf("owner = %q, want the local person", record.Owner)
	}
	stored, err := (oauthflow.VaultStore{Dir: dir}).Load(t.Context(), mcpregistry.OAuthSlot(oauthTestServer))
	if err != nil {
		t.Fatalf("load tokens: %v", err)
	}
	if stored.AccessToken != "AT-connected" || stored.RefreshToken != "RT-connected" {
		t.Fatalf("stored tokens = %q/%q, want the provider's", stored.AccessToken, stored.RefreshToken)
	}
	if len(probed) != 1 || probed[0] != "Bearer AT-connected" {
		t.Fatalf("probes = %q, want one probe with the new token", probed)
	}
}

func TestMCPListNamesWhyAnOAuthServerStoppedInEnglishAndFrench(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want []string
	}{
		{
			name: "english",
			lang: i18n.English,
			want: []string{
				"the sign in of the MCP server nettle has expired, connect it again",
				"the sign in of the MCP server linear could not be renewed because its provider did not answer, try again later",
			},
		},
		{
			name: "french",
			lang: i18n.French,
			want: []string{
				"la connexion du serveur MCP nettle a expiré, reconnectez-le",
				"la connexion du serveur MCP linear n'a pas pu être renouvelée, le fournisseur n'a pas répondu, réessayez plus tard",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
			if err := store.AddMCPServers([]state.MCPServer{
				{Name: oauthTestServer, Transport: "http", URL: "https://nettle.example.test/mcp", Status: state.MCPPending, Cause: mcpregistry.CauseOAuthExpired},
				{Name: "linear", Transport: "http", URL: "https://linear.example.test/mcp", Status: state.MCPFailed, Cause: mcpregistry.CauseOAuthUnavailable},
			}); err != nil {
				t.Fatalf("AddMCPServers: %v", err)
			}
			registry := mcpRegistry{cliMessages: clitext.NewMessages(), lang: func() i18n.Language { return tc.lang }, store: store}
			cmds := map[string]contracts.Cmd{verbMCPList: mustCmd(registry.listVerb())}
			list, err := runMCP(t, cmds, verbMCPList, nil)
			if err != nil {
				t.Fatalf("list: %v", err)
			}
			for _, want := range tc.want {
				if !strings.Contains(list, want) {
					t.Fatalf("list = %q, want it to contain %q", list, want)
				}
			}
		})
	}
}

func TestConnectRefusesAPlainHTTPServerBeforeAnyRequest(t *testing.T) {
	useVaultState(t)
	provider := connectProvider(t)
	dir := vault.DefaultDir()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	plain := "http://" + strings.TrimPrefix(provider.URL, "https://") + "/mcp"
	if err := store.AddMCPServers([]state.MCPServer{{Name: oauthTestServer, Transport: "http", URL: plain, Status: state.MCPPending}}); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	registry := mcpRegistry{
		cliMessages: clitext.NewMessages(),
		lang:        func() i18n.Language { return i18n.English },
		store:       store,
		keeper:      mcpregistry.NewKeeperWithClient(dir, providerClient(provider)),
		signIn:      new(oauthflow.Gate),
		linkTo: func(authURL string) {
			t.Errorf("an authorization link %q was handed out for a plain HTTP server", authURL)
		},
	}
	cmds := map[string]contracts.Cmd{verbMCPConnect: mustCmd(registry.connectVerb())}
	if _, err := runMCP(t, cmds, verbMCPConnect, map[string]string{paramName: oauthTestServer}); !errors.Is(err, mcpauth.ErrInsecureServer) {
		t.Fatalf("connect = %v, want ErrInsecureServer", err)
	}
}

func TestConnectRefusesAServerOfAnotherPerson(t *testing.T) {
	useVaultState(t)
	provider := connectProvider(t)
	dir := vault.DefaultDir()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddMCPServers([]state.MCPServer{{Name: oauthTestServer, Transport: "http", URL: provider.URL + "/mcp", Status: state.MCPPending, Owner: headerOtherPerson}}); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	registry := mcpRegistry{
		cliMessages: clitext.NewMessages(),
		lang:        func() i18n.Language { return i18n.English },
		store:       store,
		probe: func(context.Context, agent.MCPServer) mcpweight.Result {
			return mcpweight.Result{Measured: true}
		},
		keeper:  mcpregistry.NewKeeperWithClient(dir, providerClient(provider)),
		signIn:  new(oauthflow.Gate),
		signIns: newSignInWaits(),
		linkTo: func(authURL string) {
			t.Errorf("an authorization link %q was handed out for a server of another person", authURL)
			browserReturnsFromTheProvider(t, authURL)
		},
	}
	otherPersonTurn := registry.signIns.watch(headerOtherPerson)
	cmds := map[string]contracts.Cmd{verbMCPConnect: mustCmd(registry.connectVerb())}
	_, err := runMCP(t, cmds, verbMCPConnect, map[string]string{paramName: oauthTestServer})
	if err == nil {
		t.Fatal("connect accepted a server that belongs to another person")
	}
	if !strings.Contains(err.Error(), "belongs to another person") {
		t.Fatalf("connect refused with %q, want the refusal that the server belongs to another person", err)
	}
	record, ok := store.FindMCPServer(oauthTestServer)
	if !ok {
		t.Fatal("the refused connect removed the server")
	}
	if record.Owner != headerOtherPerson {
		t.Fatalf("owner = %q after the refused connect, want %q", record.Owner, headerOtherPerson)
	}
	if record.OAuth != nil {
		t.Fatalf("the refused connect stored OAuth endpoints %+v, want none", record.OAuth)
	}
	if record.Status != state.MCPPending {
		t.Fatalf("status after the refused connect = %q, want pending", record.Status)
	}
	select {
	case <-otherPersonTurn:
		t.Fatal("the refused connect woke a turn of the other person")
	default:
	}
}

func assertWoken(t *testing.T, woken <-chan struct{}) {
	t.Helper()
	select {
	case <-woken:
	default:
		t.Fatal("the connect did not wake the turns waiting for the local person's sign in")
	}
}
