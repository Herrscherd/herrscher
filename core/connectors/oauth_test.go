package connectors

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

const (
	oauthGoodCode  = "good-code"
	oauthAccess    = "access-one"
	oauthRefreshed = "access-two"
	oauthRefresh   = "refresh-one"
	oauthClient    = "client-test"
)

type memoryTokens struct {
	mu    sync.Mutex
	slots map[string]oauthflow.Tokens
}

func newMemoryTokens() *memoryTokens {
	return &memoryTokens{slots: make(map[string]oauthflow.Tokens)}
}

func (m *memoryTokens) Load(_ context.Context, slot string) (oauthflow.Tokens, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tokens, held := m.slots[slot]
	if !held {
		return oauthflow.Tokens{}, oauthflow.ErrNoTokens
	}
	return tokens, nil
}

func (m *memoryTokens) Save(_ context.Context, slot string, tokens oauthflow.Tokens) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.slots[slot] = tokens
	return nil
}

func (m *memoryTokens) Forget(_ context.Context, slot string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.slots, slot)
	return nil
}

func (m *memoryTokens) held() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.slots)
}

type fakeOAuthProvider struct {
	t                *testing.T
	server           *httptest.Server
	denied           bool
	refuseRefresh    bool
	refuseUnnamed    bool
	refreshClientsMu sync.Mutex
	refreshClients   []string
	revokeRefused    bool
	holdRevoke       func(context.Context)
	revocationsMu    sync.Mutex
	revocations      []url.Values
}

func newFakeOAuthProvider(t *testing.T) *fakeOAuthProvider {
	t.Helper()
	provider := &fakeOAuthProvider{t: t}
	mux := http.NewServeMux()
	mux.HandleFunc("/authorize", provider.authorize)
	mux.HandleFunc("/token", provider.token)
	mux.HandleFunc("/revoke", provider.revoke)
	provider.server = httptest.NewTLSServer(mux)
	t.Cleanup(provider.server.Close)
	return provider
}

func (p *fakeOAuthProvider) endpoint() connector.OAuthEndpoint {
	return connector.OAuthEndpoint{
		AuthURL:       p.server.URL + "/authorize",
		TokenURL:      p.server.URL + "/token",
		ClientID:      oauthClient,
		RevocationURL: p.server.URL + "/revoke",
	}
}

func (p *fakeOAuthProvider) revoke(writer http.ResponseWriter, request *http.Request) {
	if err := request.ParseForm(); err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)
		return
	}
	p.revocationsMu.Lock()
	p.revocations = append(p.revocations, request.PostForm)
	p.revocationsMu.Unlock()
	if p.holdRevoke != nil {
		p.holdRevoke(request.Context())
	}
	if request.Context().Err() != nil {
		panic(http.ErrAbortHandler)
	}
	if p.revokeRefused {
		writer.WriteHeader(http.StatusInternalServerError)
		return
	}
	writer.WriteHeader(http.StatusOK)
}

func (p *fakeOAuthProvider) revoked() []url.Values {
	p.revocationsMu.Lock()
	defer p.revocationsMu.Unlock()
	return append([]url.Values(nil), p.revocations...)
}

func (p *fakeOAuthProvider) authorize(writer http.ResponseWriter, request *http.Request) {
	redirect, err := url.Parse(request.URL.Query().Get("redirect_uri"))
	if err != nil {
		http.Error(writer, "no redirect", http.StatusBadRequest)
		return
	}
	answer := url.Values{"state": {request.URL.Query().Get("state")}}
	if p.denied {
		answer.Set("error", "access_denied")
	} else {
		answer.Set("code", oauthGoodCode)
	}
	redirect.RawQuery = answer.Encode()
	http.Redirect(writer, request, redirect.String(), http.StatusFound)
}

func (p *fakeOAuthProvider) token(writer http.ResponseWriter, request *http.Request) {
	if err := request.ParseForm(); err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)
		return
	}
	switch request.PostForm.Get("grant_type") {
	case "authorization_code":
		if request.PostForm.Get("code") != oauthGoodCode {
			http.Error(writer, "bad code", http.StatusBadRequest)
			return
		}
		p.writeOAuthTokens(writer, oauthAccess, oauthRefresh)
	case "refresh_token":
		if p.refuseUnnamed {
			writer.WriteHeader(http.StatusForbidden)
			if _, err := fmt.Fprint(writer, "<html>blocked by the gateway</html>"); err != nil {
				p.t.Errorf("the provider could not answer: %v", err)
			}
			return
		}
		p.refreshClientsMu.Lock()
		p.refreshClients = append(p.refreshClients, request.PostForm.Get("client_id"))
		p.refreshClientsMu.Unlock()
		if p.refuseRefresh || request.PostForm.Get("refresh_token") != oauthRefresh {
			writer.Header().Set("Content-Type", "application/json")
			writer.WriteHeader(http.StatusBadRequest)
			if _, err := fmt.Fprint(writer, `{"error":"invalid_grant"}`); err != nil {
				p.t.Errorf("the provider could not answer: %v", err)
			}
			return
		}
		p.writeOAuthTokens(writer, oauthRefreshed, oauthRefresh)
	default:
		http.Error(writer, "unknown grant", http.StatusBadRequest)
	}
}

func (p *fakeOAuthProvider) writeOAuthTokens(writer http.ResponseWriter, access, refresh string) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprintf(writer, `{"access_token":%q,"refresh_token":%q,"expires_in":3600}`, access, refresh); err != nil {
		p.t.Errorf("the provider could not answer: %v", err)
	}
}

func browseTo(t *testing.T, provider *fakeOAuthProvider, wait *sync.WaitGroup) func(string) {
	t.Helper()
	return func(link string) {
		wait.Go(func() {
			request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, link, http.NoBody)
			if err != nil {
				t.Errorf("the link could not be requested: %v", err)
				return
			}
			response, err := provider.server.Client().Do(request)
			if err != nil {
				t.Errorf("the browser could not reach the link: %v", err)
				return
			}
			if err := response.Body.Close(); err != nil {
				t.Errorf("the browser could not close the answer: %v", err)
			}
		})
	}
}

func oauthService(t *testing.T, provider *fakeOAuthProvider) (*connectorstest.Fake, Service, *memoryTokens) {
	t.Helper()
	return oauthServiceWith(t, provider, provider.endpoint())
}

func oauthServiceWith(t *testing.T, provider *fakeOAuthProvider, endpoint connector.OAuthEndpoint) (*connectorstest.Fake, Service, *memoryTokens) {
	t.Helper()
	fake := connectorstest.New(t, testFamily)
	fake.UseOAuth(endpoint)
	fake.UseSignInPages(connector.Pages{}, "forge.example.test")
	store := newMemoryTokens()
	catalog := Open(filepath.Join(t.TempDir(), "drives"), testFamily)
	service := NewService(catalog, fake.Connector()).WithTokenStore(store).WithOAuthClient(provider.server.Client())
	return fake, service, store
}

func oauthInstance(name string) Instance {
	return Instance{Name: name, Kind: connectorstest.KindOAuth}
}

func connectOAuthInstance(t *testing.T, provider *fakeOAuthProvider, service Service) {
	t.Helper()
	var browser sync.WaitGroup
	t.Cleanup(browser.Wait)
	if err := service.ConnectOAuth(t.Context(), oauthInstance(testInstance), browseTo(t, provider, &browser), OAuthPages{}, nil); err != nil {
		t.Fatalf("ConnectOAuth: %v", err)
	}
}

func TestConnectOAuthKeepsTheTokensAndHandsThePluginOnlyTheAccessToken(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	fake, service, store := oauthService(t, provider)
	connectOAuthInstance(t, provider, service)

	tokens, err := store.Load(t.Context(), service.tokenSlot(testInstance))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if tokens.AccessToken != oauthAccess || tokens.RefreshToken != oauthRefresh {
		t.Fatalf("the vault holds %v, want both tokens of the sign in", tokens)
	}
	if _, err := service.Catalog().Find(testInstance); err != nil {
		t.Fatalf("Find: %v", err)
	}
	if _, err := service.build(t.Context(), oauthInstance(testInstance)); err != nil {
		t.Fatalf("build: %v", err)
	}
	if got := fake.Lent(); len(got) != 1 || got[0] != oauthAccess {
		t.Fatalf("the plugin was lent %q, want the access token alone", got)
	}
}

func TestFailedSignInLeavesNoInstanceAndNoTokens(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	provider.denied = true
	_, service, store := oauthService(t, provider)
	var browser sync.WaitGroup
	t.Cleanup(browser.Wait)

	err := service.ConnectOAuth(t.Context(), oauthInstance(testInstance), browseTo(t, provider, &browser), OAuthPages{}, nil)
	if !errors.Is(err, oauthflow.ErrProviderRefused) {
		t.Fatalf("ConnectOAuth = %v, want ErrProviderRefused", err)
	}
	if _, findErr := service.Catalog().Find(testInstance); findErr == nil {
		t.Fatal("a refused sign in recorded an instance")
	}
	if store.held() != 0 {
		t.Fatal("a refused sign in kept tokens")
	}
}

func TestRemoveRevokesTheTokensWithTheInstance(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, store := oauthService(t, provider)
	connectOAuthInstance(t, provider, service)

	outcome, err := service.Remove(t.Context(), testInstance)
	if err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if outcome != RevocationConfirmed {
		t.Fatalf("Remove outcome = %v, want a confirmed revocation", outcome)
	}
	revocations := provider.revoked()
	if len(revocations) != 1 || revocations[0].Get("token") != oauthRefresh || revocations[0].Get("token_type_hint") != "refresh_token" || revocations[0].Get("client_id") != oauthClient {
		t.Fatalf("revocations sent = %v, want the refresh token with its hint and the client ID", revocations)
	}
	if _, err := store.Load(t.Context(), service.tokenSlot(testInstance)); !errors.Is(err, oauthflow.ErrNoTokens) {
		t.Fatalf("after Remove the vault still holds the tokens: %v", err)
	}
	if _, err := service.Catalog().Find(testInstance); err == nil {
		t.Fatal("Remove left the instance in the catalogue")
	}
}

func TestRemoveDropsTheTokensAndWarnsWhenTheProviderDoesNotConfirmTheRevocation(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	provider.revokeRefused = true
	_, service, store := oauthService(t, provider)
	connectOAuthInstance(t, provider, service)

	outcome, err := service.Remove(t.Context(), testInstance)
	if err != nil {
		t.Fatalf("Remove with a refused revocation = %v, want the instance removed", err)
	}
	if outcome != RevocationNotConfirmed {
		t.Fatalf("Remove outcome = %v, want the refused revocation reported", outcome)
	}
	if _, err := store.Load(t.Context(), service.tokenSlot(testInstance)); !errors.Is(err, oauthflow.ErrNoTokens) {
		t.Fatalf("after a refused revocation the vault still holds the tokens: %v", err)
	}
	if _, err := service.Catalog().Find(testInstance); err == nil {
		t.Fatal("a refused revocation left the instance in the catalogue")
	}
}

func TestRemoveSendsNothingWhenTheKindNamesNoRevocationEndpoint(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	endpoint := provider.endpoint()
	endpoint.RevocationURL = ""
	_, service, store := oauthServiceWith(t, provider, endpoint)
	connectOAuthInstance(t, provider, service)

	outcome, err := service.Remove(t.Context(), testInstance)
	if err != nil || outcome != RevocationNotRequired {
		t.Fatalf("Remove without a revocation endpoint = %v, outcome %v, want no revocation asked", err, outcome)
	}
	if got := provider.revoked(); len(got) != 0 {
		t.Fatalf("a kind with no revocation endpoint was sent %d revocations", len(got))
	}
	if _, err := store.Load(t.Context(), service.tokenSlot(testInstance)); !errors.Is(err, oauthflow.ErrNoTokens) {
		t.Fatalf("after Remove the vault still holds the tokens: %v", err)
	}
}

func TestRemoveWithoutTheClientIDDropsTheTokensAndReportsNoRevocation(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, store := oauthServiceWith(t, provider, clientIDSettingEndpoint(provider))
	if err := service.Catalog().Add(t.Context(), oauthInstance(testInstance), nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := store.Save(t.Context(), service.tokenSlot(testInstance), oauthflow.Tokens{RefreshToken: oauthRefresh}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	outcome, err := service.Remove(t.Context(), testInstance)
	if err != nil {
		t.Fatalf("Remove without the client ID = %v, want the instance removed", err)
	}
	if outcome != RevocationNotConfirmed {
		t.Fatalf("Remove outcome = %v, want the revocation reported as not confirmed", outcome)
	}
	if got := provider.revoked(); len(got) != 0 {
		t.Fatalf("a revocation was sent without the client ID: %d", len(got))
	}
	if _, err := store.Load(t.Context(), service.tokenSlot(testInstance)); !errors.Is(err, oauthflow.ErrNoTokens) {
		t.Fatalf("after Remove the vault still holds the tokens: %v", err)
	}
	if _, err := service.Catalog().Find(testInstance); err == nil {
		t.Fatal("Remove left the instance in the catalogue")
	}
}

func TestRefusedRefreshAsksToReconnectOnlyThatInstance(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	provider.refuseRefresh = true
	fake, service, store := oauthService(t, provider)
	stale := oauthflow.Tokens{AccessToken: "stale", RefreshToken: oauthRefresh, Expiry: time.Now().Add(-time.Hour)}
	fresh := oauthflow.Tokens{AccessToken: "fresh", RefreshToken: oauthRefresh, Expiry: time.Now().Add(time.Hour)}
	for _, name := range []string{"stale-one", "fresh-one"} {
		if err := service.Catalog().Add(t.Context(), oauthInstance(name), nil, ""); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}
	if err := store.Save(t.Context(), service.tokenSlot("stale-one"), stale); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := store.Save(t.Context(), service.tokenSlot("fresh-one"), fresh); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if _, err := service.build(t.Context(), oauthInstance("stale-one")); !errors.Is(err, oauthflow.ErrReconnect) {
		t.Fatalf("build of the refused instance = %v, want ErrReconnect", err)
	}
	if _, err := service.build(t.Context(), oauthInstance("fresh-one")); err != nil {
		t.Fatalf("build of the other instance: %v", err)
	}
	if got := fake.Lent(); len(got) != 1 || got[0] != "fresh" {
		t.Fatalf("the plugin was lent %q, want the fresh token of the other instance", got)
	}
}

func TestPluginCannotReplaceTheAccessToken(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, _ := oauthService(t, provider)
	connectOAuthInstance(t, provider, service)

	secrets := oauthSecrets{inner: instanceSecrets{catalog: service.catalog, name: testInstance}, slot: service.tokenSlot(testInstance)}
	secret, err := connector.NewSecret("replaced")
	if err != nil {
		t.Fatalf("connector.NewSecret: %v", err)
	}
	if err := secrets.Replace(t.Context(), connector.AccessToken, secret); !errors.Is(err, connector.ErrUndeclaredSecret) {
		t.Fatalf("Replace = %v, want ErrUndeclaredSecret", err)
	}
}

func TestConnectOAuthRefusesAKindThatRunsNoBrowserSignIn(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, _ := oauthService(t, provider)
	err := service.ConnectOAuth(t.Context(), Instance{Name: testInstance, Kind: connectorstest.KindPlain}, func(string) {}, OAuthPages{}, nil)
	if !errors.Is(err, ErrNotOAuthKind) {
		t.Fatalf("ConnectOAuth = %v, want ErrNotOAuthKind", err)
	}
}

func TestTheOAuthPluginReadsOnlyItsAccessToken(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	fake, _, _ := oauthService(t, provider)
	connectorstest.CheckOAuth(t, fake.Connector())
}

func TestAnInstanceWhoseRefusedTokensAreGoneIsListedToReconnect(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	provider.refuseRefresh = true
	_, service, store := oauthService(t, provider)
	stale := oauthflow.Tokens{AccessToken: "stale", RefreshToken: oauthRefresh, Expiry: time.Now().Add(-time.Hour)}
	fresh := oauthflow.Tokens{AccessToken: "fresh", RefreshToken: oauthRefresh, Expiry: time.Now().Add(time.Hour)}
	for _, name := range []string{"stale-one", "fresh-one"} {
		if err := service.Catalog().Add(t.Context(), oauthInstance(name), nil, ""); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}
	if err := store.Save(t.Context(), service.tokenSlot("stale-one"), stale); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := store.Save(t.Context(), service.tokenSlot("fresh-one"), fresh); err != nil {
		t.Fatalf("Save: %v", err)
	}
	operator := Operator()

	listed, err := service.Visible(t.Context(), operator)
	if err != nil {
		t.Fatalf("Visible: %v", err)
	}
	for _, listing := range listed {
		if listing.NeedsReconnect {
			t.Fatalf("instance %s is listed to reconnect before any refusal", listing.Name)
		}
	}

	_, err = service.build(t.Context(), oauthInstance("stale-one"))
	if !errors.Is(err, oauthflow.ErrReconnect) {
		t.Fatalf("build of the refused instance = %v, want ErrReconnect", err)
	}
	listed, err = service.Visible(t.Context(), operator)
	if err != nil {
		t.Fatalf("Visible after the refusal: %v", err)
	}
	reconnect := make(map[string]bool)
	for _, listing := range listed {
		reconnect[listing.Name] = listing.NeedsReconnect
	}
	if !reconnect["stale-one"] {
		t.Fatal("the refused instance is not listed to reconnect")
	}
	if reconnect["fresh-one"] {
		t.Fatal("the healthy instance is listed to reconnect")
	}
}

func TestASecondConnectionToTheSameNameSaysItIsInProgressAndLeavesTheFirstTokensAlone(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, store := oauthService(t, provider)
	first := oauthflow.Tokens{AccessToken: "first", RefreshToken: "first-refresh", Expiry: time.Now().Add(time.Hour)}
	if err := store.Save(t.Context(), service.tokenSlot(testInstance), first); err != nil {
		t.Fatalf("Save: %v", err)
	}
	name, err := contracts.ParseConnectorName(testInstance)
	if err != nil {
		t.Fatalf("ParseConnectorName: %v", err)
	}
	release, err := service.reserveName(name)
	if err != nil {
		t.Fatalf("reserveName: %v", err)
	}
	defer release()
	var browser sync.WaitGroup
	t.Cleanup(browser.Wait)

	err = service.ConnectOAuth(t.Context(), oauthInstance(testInstance), browseTo(t, provider, &browser), OAuthPages{}, nil)
	if !errors.Is(err, ErrSignInNameBusy) {
		t.Fatalf("second ConnectOAuth = %v, want ErrSignInNameBusy while the name is taken", err)
	}
	if _, busy := errors.AsType[*ExistsError](err); busy {
		t.Fatal("a sign in under way is reported as an instance that already exists")
	}
	held, err := store.Load(t.Context(), service.tokenSlot(testInstance))
	if err != nil || held.AccessToken != "first" || held.RefreshToken != "first-refresh" {
		t.Fatalf("the tokens of the first connection = %v, %v, want them untouched", held, err)
	}
	if _, findErr := service.Catalog().Find(testInstance); findErr == nil {
		t.Fatal("the refused second connection recorded an instance")
	}
}

func reservationExists(t *testing.T, service Service) bool {
	t.Helper()
	parsed, err := contracts.ParseConnectorName(testInstance)
	if err != nil {
		t.Fatalf("ParseConnectorName: %v", err)
	}
	_, statErr := os.Stat(filepath.Join(service.Catalog().Dir(), service.reserveFile(parsed)))
	if errors.Is(statErr, os.ErrNotExist) {
		return false
	}
	if statErr != nil {
		t.Fatalf("Stat of the reservation: %v", statErr)
	}
	return true
}

func TestTheReservationFileIsRemovedWhenASignInSucceeds(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, _ := oauthService(t, provider)
	connectOAuthInstance(t, provider, service)
	if reservationExists(t, service) {
		t.Fatal("the reservation file of a finished sign in is still there")
	}
}

func TestTheReservationFileIsRemovedWhenASignInFails(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	provider.denied = true
	_, service, _ := oauthService(t, provider)
	var browser sync.WaitGroup
	t.Cleanup(browser.Wait)

	if err := service.ConnectOAuth(t.Context(), oauthInstance(testInstance), browseTo(t, provider, &browser), OAuthPages{}, nil); !errors.Is(err, oauthflow.ErrProviderRefused) {
		t.Fatalf("ConnectOAuth = %v, want ErrProviderRefused", err)
	}
	if reservationExists(t, service) {
		t.Fatal("the reservation file of a failed sign in is still there")
	}
}

func TestTheFirstHoldersReservationFileSurvivesABusyNameAndIsRemovedAfterIt(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, _ := oauthService(t, provider)
	name, err := contracts.ParseConnectorName(testInstance)
	if err != nil {
		t.Fatalf("ParseConnectorName: %v", err)
	}
	release, err := service.reserveName(name)
	if err != nil {
		t.Fatalf("reserveName: %v", err)
	}
	var browser sync.WaitGroup
	t.Cleanup(browser.Wait)

	if err := service.ConnectOAuth(t.Context(), oauthInstance(testInstance), browseTo(t, provider, &browser), OAuthPages{}, nil); !errors.Is(err, ErrSignInNameBusy) {
		t.Fatalf("ConnectOAuth = %v, want ErrSignInNameBusy", err)
	}
	if !reservationExists(t, service) {
		t.Fatal("the second connection removed the reservation of the first holder")
	}
	release()
	if reservationExists(t, service) {
		t.Fatal("the reservation file is still there after its holder ended")
	}
}

type unreadableSlot struct {
	*memoryTokens

	slot string
}

func (u unreadableSlot) Load(ctx context.Context, slot string) (oauthflow.Tokens, error) {
	if slot == u.slot {
		return oauthflow.Tokens{}, errors.New("the vault is locked")
	}
	return u.memoryTokens.Load(ctx, slot)
}

func TestAnUnreadableTokenStoreFailsOnlyItsOwnInstanceInTheList(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	fake := connectorstest.New(t, testFamily)
	fake.UseOAuth(provider.endpoint())
	catalog := Open(filepath.Join(t.TempDir(), "drives"), testFamily)
	store := newMemoryTokens()
	service := NewService(catalog, fake.Connector()).WithOAuthClient(provider.server.Client())
	service = service.WithTokenStore(unreadableSlot{memoryTokens: store, slot: service.tokenSlot("broken")})
	for _, name := range []string{"broken", "fine"} {
		if err := catalog.Add(t.Context(), oauthInstance(name), nil, ""); err != nil {
			t.Fatalf("Add(%s): %v", name, err)
		}
	}
	if err := store.Save(t.Context(), service.tokenSlot("fine"), oauthflow.Tokens{AccessToken: "live", RefreshToken: oauthRefresh, Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	listed, err := service.Visible(t.Context(), Operator())
	if err != nil {
		t.Fatalf("Visible = %v: one unreadable instance must not fail the whole list", err)
	}
	seen := make(map[string]Listing)
	for _, listing := range listed {
		seen[listing.Name] = listing
	}
	if !seen["broken"].TokensUnreadable || seen["broken"].NeedsReconnect {
		t.Fatalf("broken = %+v, want it marked unreadable and not to reconnect", seen["broken"])
	}
	if seen["fine"].TokensUnreadable || seen["fine"].NeedsReconnect {
		t.Fatalf("fine = %+v, want no mark", seen["fine"])
	}
}

func TestAnUnnamedRefusalMarksTheInstanceInTheListAndKeepsItsTokens(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	provider.refuseUnnamed = true
	_, service, store := oauthService(t, provider)
	stale := oauthflow.Tokens{AccessToken: "stale", RefreshToken: oauthRefresh, Expiry: time.Now().Add(-time.Hour)}
	if err := service.Catalog().Add(t.Context(), oauthInstance("gated"), nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := store.Save(t.Context(), service.tokenSlot("gated"), stale); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if _, err := service.build(t.Context(), oauthInstance("gated")); !errors.Is(err, oauthflow.ErrUnnamedRefusal) {
		t.Fatalf("build under an unnamed refusal = %v, want ErrUnnamedRefusal", err)
	}
	held, err := store.Load(t.Context(), service.tokenSlot("gated"))
	if err != nil || held.RefreshToken != oauthRefresh || !held.NeedsSignIn {
		t.Fatalf("the vault after an unnamed refusal = %v, %v, want the refresh token kept and marked", held, err)
	}
	listed, err := service.Visible(t.Context(), Operator())
	if err != nil {
		t.Fatalf("Visible: %v", err)
	}
	if len(listed) != 1 || !listed[0].NeedsReconnect {
		t.Fatalf("Visible = %+v, want the instance marked to reconnect", listed)
	}
}

func TestAnUnreadableTokenStoreIsLoggedOncePerInstance(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	provider := newFakeOAuthProvider(t)
	fake := connectorstest.New(t, testFamily)
	fake.UseOAuth(provider.endpoint())
	catalog := Open(filepath.Join(t.TempDir(), "drives"), testFamily)
	service := NewService(catalog, fake.Connector()).WithOAuthClient(provider.server.Client())
	service = service.WithTokenStore(unreadableSlot{memoryTokens: newMemoryTokens(), slot: service.tokenSlot("broken")})
	if err := catalog.Add(t.Context(), oauthInstance("broken"), nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}

	for range 3 {
		if _, err := service.Visible(t.Context(), Operator()); err != nil {
			t.Fatalf("Visible: %v", err)
		}
	}
	if count := strings.Count(logged.String(), "oauth tokens unreadable"); count != 1 {
		t.Fatalf("the unreadable store was logged %d times for one instance, want once", count)
	}
}

func TestTheNeedsSignInFlagReadsBackFromTheVaultInList(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service in this test"))
	provider := newFakeOAuthProvider(t)
	provider.refuseUnnamed = true
	fake := connectorstest.New(t, testFamily)
	fake.UseOAuth(provider.endpoint())
	catalog := Open(filepath.Join(t.TempDir(), "drives"), testFamily)
	vaultDir := t.TempDir()
	if err := catalog.Add(t.Context(), oauthInstance("gated"), nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	stale := oauthflow.Tokens{AccessToken: "stale", RefreshToken: oauthRefresh, Expiry: time.Now().Add(-time.Hour)}
	if err := (oauthflow.VaultStore{Dir: vaultDir}).Save(t.Context(), NewService(catalog, fake.Connector()).tokenSlot("gated"), stale); err != nil {
		t.Fatalf("Save: %v", err)
	}
	first := NewService(catalog, fake.Connector()).WithTokenStore(oauthflow.VaultStore{Dir: vaultDir}).WithOAuthClient(provider.server.Client())
	if _, err := first.build(t.Context(), oauthInstance("gated")); !errors.Is(err, oauthflow.ErrUnnamedRefusal) {
		t.Fatalf("build under an unnamed refusal = %v, want ErrUnnamedRefusal", err)
	}

	reopened := NewService(catalog, fake.Connector()).WithTokenStore(oauthflow.VaultStore{Dir: vaultDir}).WithOAuthClient(provider.server.Client())
	listed, err := reopened.Visible(t.Context(), Operator())
	if err != nil {
		t.Fatalf("Visible after a reopen: %v", err)
	}
	if len(listed) != 1 || !listed[0].NeedsReconnect {
		t.Fatalf("Visible after a reopen = %+v, want the instance marked to reconnect", listed)
	}
	if _, err := reopened.build(t.Context(), oauthInstance("gated")); !errors.Is(err, oauthflow.ErrNeedsSignIn) {
		t.Fatalf("build after a reopen = %v, want ErrNeedsSignIn", err)
	}
}

func TestRemoveThenAddClearsTheNeedsSignInFlag(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, store := oauthService(t, provider)
	connectOAuthInstance(t, provider, service)
	flagged := oauthflow.Tokens{AccessToken: "stale", RefreshToken: oauthRefresh, Expiry: time.Now().Add(-time.Hour), NeedsSignIn: true}
	if err := store.Save(t.Context(), service.tokenSlot(testInstance), flagged); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if listed, err := service.Visible(t.Context(), Operator()); err != nil || len(listed) != 1 || !listed[0].NeedsReconnect {
		t.Fatalf("Visible of a flagged instance = %+v, %v, want the mark", listed, err)
	}

	if _, err := service.Remove(t.Context(), testInstance); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	connectOAuthInstance(t, provider, service)

	listed, err := service.Visible(t.Context(), Operator())
	if err != nil {
		t.Fatalf("Visible after add: %v", err)
	}
	if len(listed) != 1 || listed[0].NeedsReconnect {
		t.Fatalf("Visible after remove and add = %+v, want no mark", listed)
	}
	held, err := store.Load(t.Context(), service.tokenSlot(testInstance))
	if err != nil || held.NeedsSignIn {
		t.Fatalf("the tokens after remove and add = %v, %v, want the flag cleared", held, err)
	}
}

func TestAFailedForgetAfterTheTokensAsksToRemoveAgain(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	fake, service, store := oauthService(t, provider)
	connectOAuthInstance(t, provider, service)
	fake.SetForgetBroken(true)

	if _, err := service.Remove(t.Context(), testInstance); !errors.Is(err, ErrRemoveAgain) {
		t.Fatalf("Remove with a failing connector = %v, want ErrRemoveAgain", err)
	}
	if _, err := service.Catalog().Find(testInstance); err != nil {
		t.Fatalf("the instance left the catalogue before its files were forgotten: %v", err)
	}
	if _, err := store.Load(t.Context(), service.tokenSlot(testInstance)); !errors.Is(err, oauthflow.ErrNoTokens) {
		t.Fatalf("the tokens after the first remove = %v, want them dropped", err)
	}

	fake.SetForgetBroken(false)
	if _, err := service.Remove(t.Context(), testInstance); err != nil {
		t.Fatalf("running remove again: %v", err)
	}
	if _, err := service.Catalog().Find(testInstance); err == nil {
		t.Fatal("running remove again left the instance in the catalogue")
	}
}

const testClientIDSetting = "client_id"

func clientIDSettingEndpoint(provider *fakeOAuthProvider) connector.OAuthEndpoint {
	endpoint := provider.endpoint()
	endpoint.ClientID = ""
	endpoint.ClientIDSetting = testClientIDSetting
	return endpoint
}

func instanceWithClientID(name, clientID string) Instance {
	return Instance{Name: name, Kind: connectorstest.KindOAuth, Settings: map[string]string{testClientIDSetting: clientID}}
}

func TestEndpointOfTakesTheClientIDOfTheInstance(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, _ := oauthServiceWith(t, provider, clientIDSettingEndpoint(provider))

	endpoint, err := service.endpointOf(instanceWithClientID(testInstance, "  "+oauthClient+"\n"))
	if err != nil {
		t.Fatalf("endpointOf: %v", err)
	}
	if endpoint.ClientID != oauthClient || endpoint.ClientIDSetting != "" {
		t.Fatalf("endpointOf = {ClientID: %q, ClientIDSetting: %q}, want the trimmed client ID and no setting", endpoint.ClientID, endpoint.ClientIDSetting)
	}
}

func TestEndpointOfRefusesAnInstanceWithoutItsClientID(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, _ := oauthServiceWith(t, provider, clientIDSettingEndpoint(provider))

	for _, clientID := range []string{"", "   "} {
		if _, err := service.endpointOf(instanceWithClientID(testInstance, clientID)); !errors.Is(err, ErrClientIDMissing) {
			t.Fatalf("endpointOf with client ID %q = %v, want ErrClientIDMissing", clientID, err)
		}
	}
	if _, err := service.endpointOf(oauthInstance(testInstance)); !errors.Is(err, ErrClientIDMissing) {
		t.Fatalf("endpointOf without the setting = %v, want ErrClientIDMissing", err)
	}
}

func TestEndpointOfKeepsTheStaticClientIDOfAKind(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, _ := oauthService(t, provider)

	endpoint, err := service.endpointOf(oauthInstance(testInstance))
	if err != nil {
		t.Fatalf("endpointOf: %v", err)
	}
	if endpoint.ClientID != oauthClient {
		t.Fatalf("endpointOf.ClientID = %q, want the static %q", endpoint.ClientID, oauthClient)
	}
}

func TestConnectOAuthRefusesAMissingClientIDBeforeBrowsing(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, _ := oauthServiceWith(t, provider, clientIDSettingEndpoint(provider))
	linked := false
	err := service.ConnectOAuth(t.Context(), instanceWithClientID(testInstance, ""), func(string) { linked = true }, OAuthPages{}, nil)
	if !errors.Is(err, ErrClientIDMissing) {
		t.Fatalf("ConnectOAuth = %v, want ErrClientIDMissing", err)
	}
	if linked {
		t.Fatal("ConnectOAuth opened a browser link without a client ID")
	}
	if _, err := service.Catalog().Find(testInstance); err == nil {
		t.Fatal("a refused sign in left the instance in the catalogue")
	}
}

func TestConnectOAuthSignsInWithTheClientIDOfTheInstance(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, store := oauthServiceWith(t, provider, clientIDSettingEndpoint(provider))
	var browser sync.WaitGroup
	t.Cleanup(browser.Wait)
	open := browseTo(t, provider, &browser)
	var links []string
	link := func(target string) {
		links = append(links, target)
		open(target)
	}
	if err := service.ConnectOAuth(t.Context(), instanceWithClientID(testInstance, oauthClient), link, OAuthPages{}, nil); err != nil {
		t.Fatalf("ConnectOAuth: %v", err)
	}
	if len(links) != 1 {
		t.Fatalf("ConnectOAuth opened %d links, want 1", len(links))
	}
	authorized, err := url.Parse(links[0])
	if err != nil {
		t.Fatalf("the link is not a URL: %v", err)
	}
	if got := authorized.Query().Get("client_id"); got != oauthClient {
		t.Fatalf("the authorization link carries client_id %q, want the instance's %q", got, oauthClient)
	}
	if store.held() != 1 {
		t.Fatalf("the sign in kept %d token slots, want 1", store.held())
	}
}

func TestRefreshSendsTheClientIDOfTheInstance(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, store := oauthServiceWith(t, provider, clientIDSettingEndpoint(provider))
	if err := service.Catalog().Add(t.Context(), instanceWithClientID("stale-one", oauthClient), nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	stale := oauthflow.Tokens{AccessToken: "stale", RefreshToken: oauthRefresh, Expiry: time.Now().Add(-time.Hour)}
	if err := store.Save(t.Context(), service.tokenSlot("stale-one"), stale); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if _, err := service.build(t.Context(), instanceWithClientID("stale-one", oauthClient)); err != nil {
		t.Fatalf("build: %v", err)
	}
	provider.refreshClientsMu.Lock()
	defer provider.refreshClientsMu.Unlock()
	if len(provider.refreshClients) != 1 || provider.refreshClients[0] != oauthClient {
		t.Fatalf("the refresh sent client IDs %q, want the instance's %q", provider.refreshClients, oauthClient)
	}
}

func TestBuildRefusesAnOAuthInstanceWithoutItsClientID(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, store := oauthServiceWith(t, provider, clientIDSettingEndpoint(provider))
	if err := service.Catalog().Add(t.Context(), instanceWithClientID("stale-one", oauthClient), nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	stale := oauthflow.Tokens{AccessToken: "stale", RefreshToken: oauthRefresh, Expiry: time.Now().Add(-time.Hour)}
	if err := store.Save(t.Context(), service.tokenSlot("stale-one"), stale); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if _, err := service.build(t.Context(), instanceWithClientID("stale-one", "")); !errors.Is(err, ErrClientIDMissing) {
		t.Fatalf("build = %v, want ErrClientIDMissing", err)
	}
	provider.refreshClientsMu.Lock()
	defer provider.refreshClientsMu.Unlock()
	if len(provider.refreshClients) != 0 {
		t.Fatalf("a refresh went out without a client ID: %q", provider.refreshClients)
	}
}

type boundedErasureTokens struct {
	*memoryTokens
}

func (s boundedErasureTokens) Forget(ctx context.Context, slot string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(3 * time.Second):
	}
	return s.memoryTokens.Forget(ctx, slot)
}

func TestRemoveKeepsTheWarningOnEveryCallUntilTheInstanceIsGone(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	provider.revokeRefused = true
	fake, service, _ := oauthService(t, provider)
	connectOAuthInstance(t, provider, service)
	fake.SetForgetBroken(true)

	outcome, err := service.Remove(t.Context(), testInstance)
	if !errors.Is(err, ErrRemoveAgain) || outcome != RevocationNotConfirmed {
		t.Fatalf("first Remove = %v, outcome %v, want ErrRemoveAgain with the refused revocation", err, outcome)
	}
	fake.SetForgetBroken(false)
	outcome, err = service.Remove(t.Context(), testInstance)
	if err != nil || outcome != RevocationNotConfirmed {
		t.Fatalf("second Remove = %v, outcome %v, want the refused revocation reported again", err, outcome)
	}
	if _, err := service.Catalog().Find(testInstance); err == nil {
		t.Fatal("the second Remove left the instance in the catalogue")
	}
}

func TestRemoveCompletesTheRevocationWhenItsCallerIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	provider := newFakeOAuthProvider(t)
	provider.holdRevoke = func(context.Context) { cancel() }
	_, service, store := oauthService(t, provider)
	connectOAuthInstance(t, provider, service)

	outcome, err := service.Remove(ctx, testInstance)
	if err != nil || outcome != RevocationConfirmed {
		t.Fatalf("Remove cancelled during the revocation = %v, outcome %v, want the removal completed", err, outcome)
	}
	if _, err := store.Load(t.Context(), service.tokenSlot(testInstance)); !errors.Is(err, oauthflow.ErrNoTokens) {
		t.Fatalf("after a cancelled Remove the vault still holds the tokens: %v", err)
	}
	if _, err := service.Catalog().Find(testInstance); err == nil {
		t.Fatal("a cancelled Remove left the instance in the catalogue")
	}
}

func TestRemoveReturnsAtItsBoundWhenTheProviderNeverAnswers(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	provider.holdRevoke = func(ctx context.Context) { <-ctx.Done() }
	_, service, _ := oauthService(t, provider)
	connectOAuthInstance(t, provider, service)
	service.forgetBound = 100 * time.Millisecond

	started := time.Now()
	outcome, err := service.Remove(t.Context(), testInstance)
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("Remove waited %v for a silent provider, want it bounded by the removal bound", elapsed)
	}
	if err != nil || outcome != RevocationNotConfirmed {
		t.Fatalf("Remove against a silent provider = %v, outcome %v, want the revocation not confirmed", err, outcome)
	}
}

func TestRemoveGivesUpAnErasureThatOutlivesItsBound(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, store := oauthService(t, provider)
	connectOAuthInstance(t, provider, service)
	service = service.WithTokenStore(boundedErasureTokens{store})
	service.forgetBound = 100 * time.Millisecond

	started := time.Now()
	_, err := service.Remove(t.Context(), testInstance)
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("Remove waited %v for an erasure that outlives the bound, want it to give up at the bound", elapsed)
	}
	if !errors.Is(err, ErrRemoveAgain) {
		t.Fatalf("Remove = %v, want ErrRemoveAgain", err)
	}
	if _, asErr := errors.AsType[*ForgetStalledError](err); !asErr {
		t.Fatalf("Remove = %v, want a *ForgetStalledError for the erasure that ran out of time", err)
	}
	if _, findErr := service.Catalog().Find(testInstance); findErr != nil {
		t.Fatalf("the instance left the catalogue before its tokens were erased: %v", findErr)
	}
}
