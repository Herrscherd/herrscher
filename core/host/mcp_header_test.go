package host

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpauth"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	headerOwnerSession = "owner-session"
	headerOtherSession = "other-session"
	headerOtherPerson  = "sam"
	headerStallBudget  = 3500 * time.Millisecond
)

type headerFixture struct {
	store    *state.State
	sessions *sessionTable
	keeper   *mcpregistry.Keeper
}

func freshTokens() oauthflow.Tokens {
	return oauthflow.Tokens{AccessToken: "AT-owner", RefreshToken: "RT-kept", Expiry: time.Now().Add(time.Hour)}
}

func expiredTokens() oauthflow.Tokens {
	return oauthflow.Tokens{AccessToken: "AT-expired", RefreshToken: "RT-kept", Expiry: time.Now().Add(-time.Hour)}
}

func newHeaderFixture(t *testing.T, provider *httptest.Server, tokens oauthflow.Tokens) headerFixture {
	t.Helper()
	useVaultState(t)
	dir := vault.DefaultDir()
	if err := (oauthflow.VaultStore{Dir: dir}).Save(t.Context(), mcpregistry.OAuthSlot(oauthTestServer), tokens); err != nil {
		t.Fatalf("Save tokens: %v", err)
	}
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddPerson(state.Person{ID: headerOtherPerson}); err != nil {
		t.Fatalf("AddPerson: %v", err)
	}
	sessions := []state.Session{
		{Name: headerOwnerSession, ChannelID: "c-owner", Vendor: backendfixture.Kind, Person: state.LocalPersonID},
		{Name: headerOtherSession, ChannelID: "c-other", Vendor: backendfixture.Kind, Person: headerOtherPerson},
	}
	for idx := range sessions {
		if err := store.AddSessionInSlot(sessions[idx], nil); err != nil {
			t.Fatalf("AddSession %s: %v", sessions[idx].Name, err)
		}
	}
	server := oauthServerAt(provider)
	server.Owner = state.LocalPersonID
	if err := store.AddMCPServers([]mcp.Record{server}); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	return headerFixture{
		store:    store,
		sessions: newSessionTable(clitext.NewMessages(), nil, nil),
		keeper:   mcpregistry.NewKeeperWithClient(dir, providerClient(provider)),
	}
}

func runHeader(t *testing.T, fx headerFixture, token, session string) (map[string]string, error) {
	t.Helper()
	return runHeaderArgs(t, fx, map[string]string{paramSession: session, paramName: oauthTestServer}, token)
}

func runHeaderArgs(t *testing.T, fx headerFixture, args map[string]string, token string) (map[string]string, error) {
	t.Helper()
	res, err := mcpHeaderRun(clitext.NewMessages(), fx.store, fx.keeper, fx.sessions)(authz.WithCallerToken(t.Context(), token), contracts.Input{Args: args})
	if err != nil {
		return nil, err
	}
	text, ok := renderedOK(res, true)
	if !ok {
		t.Fatal("the header verb returned no text")
	}
	var headers map[string]string
	if err := json.Unmarshal([]byte(text), &headers); err != nil {
		t.Fatalf("header reply %q is not JSON: %v", text, err)
	}
	return headers, nil
}

func stallingProvider(t *testing.T) *httptest.Server {
	t.Helper()
	release := make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		<-release
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	return server
}

func TestMCPHeaderServesTheOwnerSessionItsServersHeader(t *testing.T) {
	provider, _ := oauthProviderServing(t, "AT-owner")
	fx := newHeaderFixture(t, provider, freshTokens())
	headers, err := runHeader(t, fx, fx.sessions.issueToken(headerOwnerSession), headerOwnerSession)
	if err != nil {
		t.Fatalf("header for the owner session: %v", err)
	}
	if headers["Authorization"] != "Bearer AT-owner" {
		t.Fatalf("headers = %v, want the owner's bearer", headers)
	}
}

func TestMCPHeaderRefusesACallerWithoutTheSessionToken(t *testing.T) {
	provider, _ := oauthProviderServing(t, "AT-owner")
	fx := newHeaderFixture(t, provider, freshTokens())
	fx.sessions.issueToken(headerOwnerSession)
	_, err := runHeader(t, fx, "forged", headerOwnerSession)
	if !errors.Is(err, errMCPHeaderUnauthenticated) {
		t.Fatalf("error = %v, want errMCPHeaderUnauthenticated", err)
	}
}

func TestMCPHeaderRefusesAnotherPersonsSessionEvenWithItsOwnToken(t *testing.T) {
	provider, _ := oauthProviderServing(t, "AT-owner")
	fx := newHeaderFixture(t, provider, freshTokens())
	_, err := runHeader(t, fx, fx.sessions.issueToken(headerOtherSession), headerOtherSession)
	if !errors.Is(err, errMCPHeaderNotYours) {
		t.Fatalf("error = %v, want errMCPHeaderNotYours", err)
	}
}

func TestMCPHeaderRenewsAnExpiredTokenBeforeAnswering(t *testing.T) {
	provider, tokenCalls := oauthProviderServing(t, "AT-renewed")
	fx := newHeaderFixture(t, provider, expiredTokens())
	headers, err := runHeader(t, fx, fx.sessions.issueToken(headerOwnerSession), headerOwnerSession)
	if err != nil {
		t.Fatalf("header after a renewal: %v", err)
	}
	if headers["Authorization"] != "Bearer AT-renewed" {
		t.Fatalf("headers = %v, want the renewed bearer", headers)
	}
	if got := tokenCalls.Load(); got != 1 {
		t.Fatalf("%d token renewals, want one", got)
	}
}

func TestMCPHeaderRenewFlagForcesARenewalOfAFreshToken(t *testing.T) {
	provider, tokenCalls := oauthProviderServing(t, "AT-renewed")
	fx := newHeaderFixture(t, provider, freshTokens())
	args := map[string]string{paramSession: headerOwnerSession, paramName: oauthTestServer, paramRenew: renewRequested}
	headers, err := runHeaderArgs(t, fx, args, fx.sessions.issueToken(headerOwnerSession))
	if err != nil {
		t.Fatalf("forced header: %v", err)
	}
	if headers["Authorization"] != "Bearer AT-renewed" {
		t.Fatalf("headers = %v, want the forced bearer", headers)
	}
	if got := tokenCalls.Load(); got != 1 {
		t.Fatalf("%d token renewals, want one", got)
	}
}

func TestMCPHeaderAnswersWithinItsBudgetWhenTheProviderStalls(t *testing.T) {
	fx := newHeaderFixture(t, stallingProvider(t), expiredTokens())
	started := time.Now()
	_, err := runHeader(t, fx, fx.sessions.issueToken(headerOwnerSession), headerOwnerSession)
	if elapsed := time.Since(started); elapsed > headerStallBudget {
		t.Fatalf("header took %v against a stalled provider, want at most %v", elapsed, headerStallBudget)
	}
	if !errors.Is(err, errMCPHeaderUnavailable) {
		t.Fatalf("error = %v, want errMCPHeaderUnavailable", err)
	}
}

func TestSessionMCPConfigFileIsPrivateAndRemovedWhenTheSessionEnds(t *testing.T) {
	provider, _ := oauthProviderServing(t, "AT-owner")
	fx := newHeaderFixture(t, provider, freshTokens())
	sess, _ := fx.store.FindSession(headerOwnerSession)
	ctx, endSession := context.WithCancel(t.Context())
	config, err := sessionMCPConfigFile(ctx, fx.store, fx.keeper, sess, sess.Vendor)
	if err != nil {
		t.Fatalf("sessionMCPConfigFile: %v", err)
	}
	path := config.path
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("config file: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("config mode = %v, want 0600", info.Mode().Perm())
	}
	endSession()
	if !holdsWithin(t, pollEvery(t, 10*time.Millisecond), 2*time.Second, func() bool {
		_, err := os.Stat(path)
		return errors.Is(err, os.ErrNotExist)
	}) {
		t.Fatalf("config file %s still there after the session ended", path)
	}
}

func TestMCPHeaderNeverSendsTheTokenToAPlainHTTPServer(t *testing.T) {
	provider, tokenCalls := oauthProviderServing(t, "AT-owner")
	fx := newHeaderFixture(t, provider, freshTokens())
	plain := "http://" + strings.TrimPrefix(provider.URL, "https://") + "/mcp"
	if _, err := fx.store.UpdateMCPServer(oauthTestServer, func(server *mcp.Record) { server.URL = plain }); err != nil {
		t.Fatalf("UpdateMCPServer: %v", err)
	}
	headers, err := runHeader(t, fx, fx.sessions.issueToken(headerOwnerSession), headerOwnerSession)
	if !errors.Is(err, mcpauth.ErrInsecureServer) {
		t.Fatalf("header = %v, %v, want ErrInsecureServer", headers, err)
	}
	if headers != nil {
		t.Fatalf("headers = %v, want none for a plain HTTP server", headers)
	}
	if got := tokenCalls.Load(); got != 0 {
		t.Fatalf("%d token requests for a plain HTTP server, want none", got)
	}
}

func TestMCPHeaderRefusesAPlainHTTPServerInFrench(t *testing.T) {
	provider, _ := oauthProviderServing(t, "AT-owner")
	fx := newHeaderFixture(t, provider, freshTokens())
	plain := "http://" + strings.TrimPrefix(provider.URL, "https://") + "/mcp"
	if _, err := fx.store.UpdateMCPServer(oauthTestServer, func(server *mcp.Record) { server.URL = plain }); err != nil {
		t.Fatalf("UpdateMCPServer: %v", err)
	}
	_, err := runHeader(t, fx, fx.sessions.issueToken(headerOwnerSession), headerOwnerSession)
	if !errors.Is(err, mcpauth.ErrInsecureServer) {
		t.Fatalf("header error = %v, want ErrInsecureServer", err)
	}
	text := LocalizeError(clitext.NewMessages(), i18n.French, err).Error()
	if !strings.Contains(text, "en HTTP simple") || !strings.Contains(text, oauthTestServer) {
		t.Fatalf("french refusal = %q, want it to name %s and say the server is reached over plain HTTP", text, oauthTestServer)
	}
	if strings.Contains(text, "plain HTTP") {
		t.Fatalf("french refusal = %q, still carries the English text", text)
	}
}

func TestMCPHeaderMarksTheServerWhenItsTokenIsRefused(t *testing.T) {
	provider, tokenCalls := oauthProviderServing(t, "AT-nobody")
	fx := newHeaderFixture(t, provider, freshTokens())
	_, err := runHeader(t, fx, fx.sessions.issueToken(headerOwnerSession), headerOwnerSession)
	if !errors.Is(err, errMCPHeaderNotYours) {
		t.Fatalf("error = %v, want errMCPHeaderNotYours", err)
	}
	if got := tokenCalls.Load(); got != 1 {
		t.Fatalf("%d token renewals for a refused token, want exactly one", got)
	}
	record, ok := fx.store.FindMCPServer(oauthTestServer)
	if !ok || record.Cause != mcpregistry.CauseOAuthExpired {
		t.Fatalf("cause after a refused token = %q, want %q", record.Cause, mcpregistry.CauseOAuthExpired)
	}
}

func TestMCPHeaderMarksTheServerWhenItsRenewedTokenIsRefused(t *testing.T) {
	provider, tokenCalls := oauthProviderServing(t, "AT-nobody")
	fx := newHeaderFixture(t, provider, expiredTokens())
	_, err := runHeader(t, fx, fx.sessions.issueToken(headerOwnerSession), headerOwnerSession)
	if !errors.Is(err, errMCPHeaderNotYours) {
		t.Fatalf("error = %v, want errMCPHeaderNotYours", err)
	}
	if got := tokenCalls.Load(); got != 1 {
		t.Fatalf("%d token renewals for a refused token, want exactly one", got)
	}
	record, ok := fx.store.FindMCPServer(oauthTestServer)
	if !ok || record.Cause != mcpregistry.CauseOAuthExpired {
		t.Fatalf("cause after a refused renewed token = %q, want %q", record.Cause, mcpregistry.CauseOAuthExpired)
	}
}
