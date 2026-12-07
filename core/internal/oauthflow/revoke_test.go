package oauthflow

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	revokeAccess  = "access-secret-value"
	revokeRefresh = "refresh-secret-value"
	revokeClient  = "client-test"
)

type revocationProbe struct {
	t        *testing.T
	mu       sync.Mutex
	forms    []url.Values
	methods  []string
	status   int
	response string
}

func (p *revocationProbe) handler() http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if err := request.ParseForm(); err != nil {
			p.t.Errorf("the revocation request could not be read: %v", err)
		}
		p.mu.Lock()
		p.forms = append(p.forms, request.PostForm)
		p.methods = append(p.methods, request.Method+" "+request.Header.Get("Content-Type"))
		p.mu.Unlock()
		writer.WriteHeader(p.status)
		if _, err := writer.Write([]byte(p.response)); err != nil {
			p.t.Errorf("the provider could not answer: %v", err)
		}
	})
}

func (p *revocationProbe) received() ([]url.Values, []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]url.Values(nil), p.forms...), append([]string(nil), p.methods...)
}

func answeringRevocation(t *testing.T, status int, response string) (*httptest.Server, *revocationProbe) {
	t.Helper()
	probe := &revocationProbe{t: t, status: status, response: response}
	server := httptest.NewTLSServer(probe.handler())
	t.Cleanup(server.Close)
	return server, probe
}

func revocationEndpoint(revocationURL string) contracts.OAuthEndpoint {
	return contracts.OAuthEndpoint{ClientID: revokeClient, RevocationURL: revocationURL}
}

func TestRevokeSendsTheRefreshTokenWithItsHintAndTheClientID(t *testing.T) {
	server, probe := answeringRevocation(t, http.StatusOK, "")
	endpoint := revocationEndpoint(server.URL + "/revoke")

	if err := revoke(t.Context(), trustingOAuthClient(t, server), endpoint, Tokens{AccessToken: revokeAccess, RefreshToken: revokeRefresh}, revokeTimeout); err != nil {
		t.Fatalf("Revoke = %v, want nil on a 200", err)
	}
	forms, methods := probe.received()
	if len(forms) != 1 {
		t.Fatalf("the provider received %d revocations, want 1", len(forms))
	}
	if got := forms[0].Get("token"); got != revokeRefresh {
		t.Fatalf("token = %q, want the refresh token", got)
	}
	if got := forms[0].Get("token_type_hint"); got != "refresh_token" {
		t.Fatalf("token_type_hint = %q, want refresh_token", got)
	}
	if got := forms[0].Get("client_id"); got != revokeClient {
		t.Fatalf("client_id = %q, want the client of the instance", got)
	}
	if methods[0] != "POST application/x-www-form-urlencoded" {
		t.Fatalf("request = %q, want a form POST", methods[0])
	}
}

func TestRevokeFallsBackToTheAccessTokenWithoutRefreshToken(t *testing.T) {
	server, probe := answeringRevocation(t, http.StatusOK, "")
	endpoint := revocationEndpoint(server.URL + "/revoke")

	if err := revoke(t.Context(), trustingOAuthClient(t, server), endpoint, Tokens{AccessToken: revokeAccess}, revokeTimeout); err != nil {
		t.Fatalf("Revoke = %v, want nil on a 200", err)
	}
	forms, _ := probe.received()
	if len(forms) != 1 || forms[0].Get("token") != revokeAccess || forms[0].Get("token_type_hint") != "access_token" {
		t.Fatalf("revocation = %v, want the access token with the access_token hint", forms)
	}
}

func TestRevokeSendsNothingWithoutAnHTTPSEndpointWithAHost(t *testing.T) {
	plain := httptest.NewServer((&revocationProbe{t: t, status: http.StatusOK}).handler())
	t.Cleanup(plain.Close)
	secure, probe := answeringRevocation(t, http.StatusOK, "")
	cases := []struct {
		name string
		url  string
	}{
		{"no endpoint", ""},
		{"plain http", plain.URL + "/revoke"},
		{"https without host", "https:///revoke"},
	}
	for _, tc := range cases {
		err := revoke(t.Context(), trustingOAuthClient(t, secure), revocationEndpoint(tc.url), Tokens{AccessToken: revokeAccess, RefreshToken: revokeRefresh}, revokeTimeout)
		if !errors.Is(err, ErrRevocationURL) {
			t.Fatalf("%s: Revoke = %v, want ErrRevocationURL", tc.name, err)
		}
	}
	if forms, _ := probe.received(); len(forms) != 0 {
		t.Fatalf("the provider received %d revocations for refused endpoints, want none", len(forms))
	}
}

func TestRevokeSendsNothingWhenTheTokensHoldNoToken(t *testing.T) {
	server, probe := answeringRevocation(t, http.StatusOK, "")

	if err := revoke(t.Context(), trustingOAuthClient(t, server), revocationEndpoint(server.URL+"/revoke"), Tokens{}, revokeTimeout); err != nil {
		t.Fatalf("Revoke of empty tokens = %v, want nil", err)
	}
	if forms, _ := probe.received(); len(forms) != 0 {
		t.Fatalf("the provider received %d revocations of nothing, want none", len(forms))
	}
}

func TestRevokeReportsAProviderThatDoesNotConfirm(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusInternalServerError} {
		server, _ := answeringRevocation(t, status, "")
		err := revoke(t.Context(), trustingOAuthClient(t, server), revocationEndpoint(server.URL+"/revoke"), Tokens{RefreshToken: revokeRefresh}, revokeTimeout)
		if !errors.Is(err, ErrRevocationNotConfirmed) {
			t.Fatalf("Revoke on a %d = %v, want ErrRevocationNotConfirmed", status, err)
		}
	}
}

func TestRevokeDoesNotFollowARedirect(t *testing.T) {
	var reached atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		reached.Add(1)
	}))
	t.Cleanup(target.Close)
	redirecting := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, target.URL+"/steal", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirecting.Close)
	endpoint := revocationEndpoint(redirecting.URL + "/revoke")

	err := revoke(t.Context(), trustingOAuthClient(t, redirecting), endpoint, Tokens{RefreshToken: revokeRefresh}, revokeTimeout)
	if !errors.Is(err, ErrRevocationNotConfirmed) {
		t.Fatalf("Revoke through a redirect = %v, want ErrRevocationNotConfirmed", err)
	}
	if got := reached.Load(); got != 0 {
		t.Fatalf("the redirect target was reached %d times, want 0", got)
	}
}

func TestRevokeNeverPutsTheTokenInItsError(t *testing.T) {
	echoing, _ := answeringRevocation(t, http.StatusInternalServerError, "refused "+revokeRefresh+" "+revokeAccess)
	gone := httptest.NewTLSServer(http.NotFoundHandler())
	goneURL := gone.URL + "/revoke"
	gone.Close()
	cases := []struct {
		name     string
		client   *http.Client
		endpoint string
	}{
		{"answer echoing the tokens", trustingOAuthClient(t, echoing), echoing.URL + "/revoke"},
		{"unreachable provider", trustingOAuthClient(t, echoing), goneURL},
	}
	for _, tc := range cases {
		err := revoke(t.Context(), tc.client, revocationEndpoint(tc.endpoint), Tokens{AccessToken: revokeAccess, RefreshToken: revokeRefresh}, revokeTimeout)
		if !errors.Is(err, ErrRevocationNotConfirmed) {
			t.Fatalf("%s: Revoke = %v, want ErrRevocationNotConfirmed", tc.name, err)
		}
		if strings.Contains(err.Error(), revokeRefresh) || strings.Contains(err.Error(), revokeAccess) {
			t.Fatalf("%s: the error carries a token: %v", tc.name, err)
		}
	}
}

func TestRevokeAndForgetDropsTheTokensWhenTheProviderConfirms(t *testing.T) {
	server, probe := answeringRevocation(t, http.StatusOK, "")
	store := newMemoryStore()
	slot := "oauth.family.one"
	if err := store.Save(t.Context(), slot, Tokens{AccessToken: revokeAccess, RefreshToken: revokeRefresh}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	refresher := NewRefresher(store, trustingOAuthClient(t, server))

	outcome, err := refresher.RevokeAndForget(t.Context(), slot, revocationEndpoint(server.URL+"/revoke"), recordNothing)
	if err != nil || outcome != RevocationConfirmed {
		t.Fatalf("RevokeAndForget = %v, outcome %v, want a confirmed revocation", err, outcome)
	}
	if forms, _ := probe.received(); len(forms) != 1 {
		t.Fatalf("the provider received %d revocations, want 1", len(forms))
	}
	if _, err := store.Load(t.Context(), slot); !errors.Is(err, ErrNoTokens) {
		t.Fatalf("after RevokeAndForget the store still holds the tokens: %v", err)
	}
}

func TestRevokeAndForgetDropsTheTokensWhenTheProviderDoesNotConfirm(t *testing.T) {
	server, _ := answeringRevocation(t, http.StatusInternalServerError, "")
	store := newMemoryStore()
	slot := "oauth.family.one"
	if err := store.Save(t.Context(), slot, Tokens{AccessToken: revokeAccess, RefreshToken: revokeRefresh}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	refresher := NewRefresher(store, trustingOAuthClient(t, server))

	outcome, err := refresher.RevokeAndForget(t.Context(), slot, revocationEndpoint(server.URL+"/revoke"), recordNothing)
	if err != nil || outcome != RevocationNotConfirmed {
		t.Fatalf("RevokeAndForget = %v, outcome %v, want the tokens dropped and the revocation not confirmed", err, outcome)
	}
	if _, err := store.Load(t.Context(), slot); !errors.Is(err, ErrNoTokens) {
		t.Fatalf("after a refused revocation the store still holds the tokens: %v", err)
	}
}

func TestRevokeAndForgetSendsNothingForAnInstanceWithNoTokens(t *testing.T) {
	server, probe := answeringRevocation(t, http.StatusOK, "")
	refresher := NewRefresher(newMemoryStore(), trustingOAuthClient(t, server))

	outcome, err := refresher.RevokeAndForget(t.Context(), "oauth.family.none", revocationEndpoint(server.URL+"/revoke"), recordNothing)
	if err != nil || outcome != RevocationConfirmed {
		t.Fatalf("RevokeAndForget without tokens = %v, outcome %v, want a confirmed revocation of nothing", err, outcome)
	}
	if forms, _ := probe.received(); len(forms) != 0 {
		t.Fatalf("the provider received %d revocations for an instance with no tokens, want none", len(forms))
	}
}

func TestRevokeAndForgetGivesUpOnAProviderThatNeverAnswers(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		select {
		case <-request.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	store := newMemoryStore()
	slot := "oauth.family.silent"
	if err := store.Save(t.Context(), slot, Tokens{AccessToken: revokeAccess, RefreshToken: revokeRefresh}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	refresher := NewRefresher(store, trustingOAuthClient(t, server))
	refresher.revokeLimit = 50 * time.Millisecond

	started := time.Now()
	outcome, err := refresher.RevokeAndForget(t.Context(), slot, revocationEndpoint(server.URL+"/revoke"), recordNothing)
	if err != nil || outcome != RevocationNotConfirmed {
		t.Fatalf("RevokeAndForget against a silent provider = %v, outcome %v, want the revocation not confirmed", err, outcome)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("RevokeAndForget waited %v for a silent provider, want it to give up at its revocation limit", elapsed)
	}
	if _, err := store.Load(t.Context(), slot); !errors.Is(err, ErrNoTokens) {
		t.Fatalf("after the revocation timed out the store still holds the tokens: %v", err)
	}
}

func recordNothing(Revocation) error { return nil }

func TestRevokeAndForgetRecordsTheOutcomeWhileItStillHoldsTheTokens(t *testing.T) {
	server, _ := answeringRevocation(t, http.StatusInternalServerError, "")
	store := newMemoryStore()
	slot := "oauth.family.recorded"
	if err := store.Save(t.Context(), slot, Tokens{AccessToken: revokeAccess, RefreshToken: revokeRefresh}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	refresher := NewRefresher(store, trustingOAuthClient(t, server))
	var recorded Revocation
	var stillHeld bool
	outcome, err := refresher.RevokeAndForget(t.Context(), slot, revocationEndpoint(server.URL+"/revoke"), func(revocation Revocation) error {
		recorded = revocation
		_, loadErr := store.Load(t.Context(), slot)
		stillHeld = loadErr == nil
		return nil
	})
	if err != nil || outcome != RevocationNotConfirmed {
		t.Fatalf("RevokeAndForget = %v, outcome %v, want the refused revocation reported", err, outcome)
	}
	if recorded != RevocationNotConfirmed || !stillHeld {
		t.Fatalf("the outcome was recorded %v with the tokens held %v, want the refusal recorded while the tokens are still held", recorded, stillHeld)
	}
	if _, err := store.Load(t.Context(), slot); !errors.Is(err, ErrNoTokens) {
		t.Fatalf("after RevokeAndForget the store still holds the tokens: %v", err)
	}
}

func TestRevokeAndForgetReportsAFailedRecordAndStillDropsTheTokens(t *testing.T) {
	server, _ := answeringRevocation(t, http.StatusOK, "")
	store := newMemoryStore()
	slot := "oauth.family.unrecorded"
	if err := store.Save(t.Context(), slot, Tokens{AccessToken: revokeAccess, RefreshToken: revokeRefresh}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	refresher := NewRefresher(store, trustingOAuthClient(t, server))
	recordFailure := errors.New("the record failed")
	_, err := refresher.RevokeAndForget(t.Context(), slot, revocationEndpoint(server.URL+"/revoke"), func(Revocation) error { return recordFailure })
	if !errors.Is(err, recordFailure) {
		t.Fatalf("RevokeAndForget = %v, want the failed record reported", err)
	}
	if _, err := store.Load(t.Context(), slot); !errors.Is(err, ErrNoTokens) {
		t.Fatalf("after a failed record the store still holds the tokens: %v", err)
	}
}

type accessResult struct {
	token string
	err   error
}

func TestAccessForWaitsForARevocationInFlight(t *testing.T) {
	arrived := make(chan struct{}, 1)
	release := make(chan struct{})
	var once sync.Once
	closeRelease := func() { once.Do(func() { close(release) }) }
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		arrived <- struct{}{}
		<-release
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	t.Cleanup(closeRelease)
	store := newMemoryStore()
	slot := "oauth.family.inflight"
	if err := store.Save(t.Context(), slot, Tokens{AccessToken: revokeAccess, RefreshToken: revokeRefresh, Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	refresher := NewRefresher(store, trustingOAuthClient(t, server))
	endpoint := revocationEndpoint(server.URL + "/revoke")

	revoked := make(chan error, 1)
	go func() {
		_, err := refresher.RevokeAndForget(t.Context(), slot, endpoint, recordNothing)
		revoked <- err
	}()
	within(t, arrived)
	access := make(chan accessResult, 1)
	go func() {
		token, err := refresher.AccessFor(t.Context(), slot, endpoint)
		access <- accessResult{token: token, err: err}
	}()

	select {
	case got := <-access:
		t.Fatalf("AccessFor returned %q, %v during the revocation, want it to wait for the slot lock", got.token, got.err)
	case <-time.After(100 * time.Millisecond):
	}
	closeRelease()
	if err := within(t, revoked); err != nil {
		t.Fatalf("RevokeAndForget: %v", err)
	}
	got := within(t, access)
	if got.token == revokeAccess {
		t.Fatal("AccessFor handed out the access token being revoked")
	}
	if !errors.Is(got.err, ErrNoTokens) {
		t.Fatalf("AccessFor after the revocation = %q, %v, want ErrNoTokens", got.token, got.err)
	}
}
