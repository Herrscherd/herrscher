package mcpcmd_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpauth"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const otherPerson = "sam"

func signInProvider(t *testing.T) *httptest.Server {
	t.Helper()
	pages := http.NewServeMux()
	provider := servedBy(t, pages)
	pages.HandleFunc("/.well-known/oauth-protected-resource/", func(writer http.ResponseWriter, _ *http.Request) {
		answerJSON(t, writer, http.StatusOK, map[string]any{"resource": provider.URL + "/mcp", "authorization_servers": []string{provider.URL}})
	})
	pages.HandleFunc("/.well-known/oauth-authorization-server", func(writer http.ResponseWriter, _ *http.Request) {
		answerJSON(t, writer, http.StatusOK, map[string]any{
			"authorization_endpoint":           provider.URL + "/authorize",
			"token_endpoint":                   provider.URL + "/token",
			"registration_endpoint":            provider.URL + "/register",
			"code_challenge_methods_supported": []string{"S256"},
		})
	})
	pages.HandleFunc("/register", func(writer http.ResponseWriter, _ *http.Request) {
		answerJSON(t, writer, http.StatusCreated, map[string]any{"client_id": "client-7"})
	})
	pages.HandleFunc("/token", func(writer http.ResponseWriter, _ *http.Request) {
		answerJSON(t, writer, http.StatusOK, map[string]any{"access_token": "AT-connected", "refresh_token": "RT-connected", "expires_in": 3600})
	})
	return provider
}

type operator struct {
	t      *testing.T
	opened []string
}

func (o *operator) Write(printed []byte) (int, error) {
	for word := range strings.FieldsSeq(string(printed)) {
		if strings.Contains(word, "/authorize?") {
			o.opened = append(o.opened, word)
			o.approve(word)
		}
	}
	return len(printed), nil
}

func (o *operator) approve(link string) {
	o.t.Helper()
	parsed, err := url.Parse(link)
	if err != nil {
		o.t.Error(err)
		return
	}
	query := parsed.Query()
	callback := query.Get("redirect_uri") + "?" + url.Values{"code": {"CODE-1"}, "state": {query.Get("state")}}.Encode()
	request, err := http.NewRequestWithContext(o.t.Context(), http.MethodGet, callback, http.NoBody)
	if err != nil {
		o.t.Error(err)
		return
	}
	response, err := new(http.Client).Do(request)
	if err != nil {
		o.t.Error(err)
		return
	}
	if err := response.Body.Close(); err != nil {
		o.t.Error(err)
	}
	if response.StatusCode != http.StatusOK {
		o.t.Errorf("callback status = %d, want %d", response.StatusCode, http.StatusOK)
	}
}

type signInAttempt struct {
	desk     *desk
	operator *operator
	probed   []string
}

func connectNettle(t *testing.T, provider *httptest.Server, server mcp.Record) (*signInAttempt, error) {
	t.Helper()
	attempt := &signInAttempt{operator: &operator{t: t}}
	server.Name, server.Transport, server.Status = nettle, mcp.TransportHTTP, mcp.StatusPending
	attempt.desk = deskOf(t, setup{
		probe:  recordingAuthorization(&attempt.probed),
		keeper: keeperThrough(t, clientOf(provider)),
		links:  attempt.operator,
	}, server)
	_, err := attempt.desk.run(t, "connect", args{"name": nettle})
	return attempt, err
}

func TestMCPConnectRunsTheSignInAgainstTheProviderAndLeavesTheServerConnected(t *testing.T) {
	provider := signInProvider(t)
	attempt, err := connectNettle(t, provider, mcp.Record{URL: provider.URL + "/mcp"})
	if err != nil {
		t.Fatal(err)
	}
	if opened := attempt.operator.opened; len(opened) != 1 || !strings.Contains(opened[0], "code_challenge_method=S256") || !strings.Contains(opened[0], "client_id=client-7") {
		t.Fatalf("authorization links = %q, want one with PKCE S256 and the registered client", opened)
	}
	record := attempt.desk.stored(t, nettle)
	if record.Status != mcp.StatusConnected || record.Owner != state.LocalPersonID {
		t.Fatalf("server after connect = %+v, want it connected and owned by the local person", record)
	}
	if record.OAuth == nil || record.OAuth.ClientID != "client-7" || record.OAuth.TokenURL != provider.URL+"/token" {
		t.Fatalf("stored OAuth = %+v, want the discovered endpoints and the registered client", record.OAuth)
	}
	tokens, err := (oauthflow.VaultStore{Dir: attempt.desk.vaultDir}).Load(t.Context(), mcpregistry.OAuthSlot(nettle))
	if err != nil {
		t.Fatal(err)
	}
	if tokens.AccessToken != "AT-connected" || tokens.RefreshToken != "RT-connected" {
		t.Fatalf("stored tokens = %q/%q, want the provider's", tokens.AccessToken, tokens.RefreshToken)
	}
	if !slices.Equal(attempt.probed, []string{"Bearer AT-connected"}) {
		t.Fatalf("probes = %q, want one probe with the new token", attempt.probed)
	}
	if signedIn := attempt.desk.sessions.signedIn; !slices.Equal(signedIn, []string{state.LocalPersonID}) {
		t.Fatalf("signed in = %q, want the sessions of the local person told once", signedIn)
	}
}

func TestMCPConnectRefusesAPlainHTTPServerBeforeAnyRequest(t *testing.T) {
	provider := signInProvider(t)
	attempt, err := connectNettle(t, provider, mcp.Record{URL: overPlainHTTP(provider.URL)})
	if !errors.Is(err, mcpauth.ErrInsecureServer) {
		t.Fatalf("connect = %v, want ErrInsecureServer", err)
	}
	if len(attempt.operator.opened) != 0 {
		t.Fatalf("links %q handed out for a plain HTTP server", attempt.operator.opened)
	}
}

func TestMCPConnectRefusesAServerOfAnotherPerson(t *testing.T) {
	provider := signInProvider(t)
	attempt, err := connectNettle(t, provider, mcp.Record{URL: provider.URL + "/mcp", Owner: otherPerson})
	if err == nil || !strings.Contains(err.Error(), "belongs to another person") {
		t.Fatalf("connect = %v, want the refusal that the server belongs to another person", err)
	}
	if len(attempt.operator.opened) != 0 {
		t.Fatalf("links %q handed out for a server of another person", attempt.operator.opened)
	}
	if record := attempt.desk.stored(t, nettle); record.Owner != otherPerson || record.OAuth != nil || record.Status != mcp.StatusPending {
		t.Fatalf("server after the refused connect = %+v, want it untouched", record)
	}
	if signedIn := attempt.desk.sessions.signedIn; len(signedIn) != 0 {
		t.Fatalf("signed in = %q after a refused connect, want nobody", signedIn)
	}
}
