package connectors

import (
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

func renewingInstance(name string) Instance {
	return Instance{Name: name, Kind: connectorstest.KindRenewing}
}

func signInRenewing(t *testing.T, service Service, name string) error {
	t.Helper()
	return service.SignInRecorded(t.Context(), renewingInstance(name), connector.SignInRun{}, func(write func() error) error {
		return write()
	})
}

func TestRenewingSignInKeepsTheRefreshTokenInTheVault(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	fake, service, store := oauthService(t, provider)
	fake.GrantTokens(oauthAccess, oauthRefresh, time.Now().Add(time.Hour))

	if err := signInRenewing(t, service, testInstance); err != nil {
		t.Fatalf("SignInRecorded: %v", err)
	}
	tokens, err := store.Load(t.Context(), service.tokenSlot(testInstance))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if tokens.AccessToken != oauthAccess || tokens.RefreshToken != oauthRefresh {
		t.Fatalf("the vault holds %v, want both tokens of the grant", tokens)
	}
	if _, err := service.Catalog().Find(testInstance); err != nil {
		t.Fatalf("Find: %v", err)
	}
	if _, err := service.build(t.Context(), renewingInstance(testInstance)); err != nil {
		t.Fatalf("build: %v", err)
	}
	if got := fake.Lent(); len(got) != 1 || got[0] != oauthAccess {
		t.Fatalf("the plugin was lent %q, want the access token alone", got)
	}
}

func TestRenewingSignInRefusesAGrantWithoutTokens(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, store := oauthService(t, provider)

	if err := signInRenewing(t, service, testInstance); !errors.Is(err, ErrGrantTokens) {
		t.Fatalf("SignInRecorded = %v, want ErrGrantTokens", err)
	}
	if _, err := service.Catalog().Find(testInstance); err == nil {
		t.Fatal("a refused grant left the instance in the catalogue")
	}
	if _, err := store.Load(t.Context(), service.tokenSlot(testInstance)); !errors.Is(err, oauthflow.ErrNoTokens) {
		t.Fatalf("a refused grant left tokens in the vault: %v", err)
	}
}

func TestRenewingInstanceRefreshesItsStaleTokenWithTheProvider(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	fake, service, store := oauthService(t, provider)
	if err := service.Catalog().Add(t.Context(), renewingInstance(testInstance), nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	stale := oauthflow.Tokens{AccessToken: "stale", RefreshToken: oauthRefresh, Expiry: time.Now().Add(-time.Hour)}
	if err := store.Save(t.Context(), service.tokenSlot(testInstance), stale); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if _, err := service.build(t.Context(), renewingInstance(testInstance)); err != nil {
		t.Fatalf("build: %v", err)
	}
	if got := fake.Lent(); len(got) != 1 || got[0] != oauthRefreshed {
		t.Fatalf("the plugin was lent %q, want the refreshed access token alone", got)
	}
	if clients := provider.refreshedBy(); len(clients) != 1 || clients[0] != oauthClient {
		t.Fatalf("the provider saw refreshes from %q, want one from the renewal client", clients)
	}
}

func TestRenewingRefusedRefreshAsksToReconnectOnlyThatInstance(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	provider.refuseRefresh = true
	_, service, store := oauthService(t, provider)
	if err := service.Catalog().Add(t.Context(), renewingInstance(testInstance), nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	stale := oauthflow.Tokens{AccessToken: "stale", RefreshToken: oauthRefresh, Expiry: time.Now().Add(-time.Hour)}
	if err := store.Save(t.Context(), service.tokenSlot(testInstance), stale); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if _, err := service.build(t.Context(), renewingInstance(testInstance)); !errors.Is(err, oauthflow.ErrReconnect) {
		t.Fatalf("build = %v, want ErrReconnect", err)
	}
}

func TestRenewingRemoveDropsTheTokensWithoutARevocation(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	fake, service, store := oauthService(t, provider)
	fake.GrantTokens(oauthAccess, oauthRefresh, time.Now().Add(time.Hour))
	if err := signInRenewing(t, service, testInstance); err != nil {
		t.Fatalf("SignInRecorded: %v", err)
	}

	outcome, err := service.Remove(t.Context(), testInstance)
	if err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if outcome != RevocationNotRequired {
		t.Fatalf("Remove outcome = %v, want no revocation required", outcome)
	}
	if revocations := provider.revoked(); len(revocations) != 0 {
		t.Fatalf("the provider was sent revocations %v for a kind that names none", revocations)
	}
	if _, err := store.Load(t.Context(), service.tokenSlot(testInstance)); !errors.Is(err, oauthflow.ErrNoTokens) {
		t.Fatalf("after Remove the vault still holds the tokens: %v", err)
	}
}

func TestRenewingHostSettingRefusedAtBuild(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, store := oauthService(t, provider)
	instance := renewingInstance(testInstance)
	instance.Settings = map[string]string{connectorstest.RenewingHost: "user@forge.example.test"}
	if err := service.Catalog().Add(t.Context(), instance, nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	fresh := oauthflow.Tokens{AccessToken: "fresh", RefreshToken: oauthRefresh, Expiry: time.Now().Add(time.Hour)}
	if err := store.Save(t.Context(), service.tokenSlot(testInstance), fresh); err != nil {
		t.Fatalf("Save: %v", err)
	}

	if _, err := service.build(t.Context(), instance); !errors.Is(err, contracts.ErrInvalidForgeHost) {
		t.Fatalf("build with a userinfo host = %v, want ErrInvalidForgeHost", err)
	}
}

func TestRenewingForgeTokenRefreshesAndFailsClosedOnRefusal(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, store := oauthService(t, provider)
	if err := service.Catalog().Add(t.Context(), renewingInstance(testInstance), nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	stale := oauthflow.Tokens{AccessToken: "stale", RefreshToken: oauthRefresh, Expiry: time.Now().Add(-time.Hour)}
	if err := store.Save(t.Context(), service.tokenSlot(testInstance), stale); err != nil {
		t.Fatalf("Save: %v", err)
	}
	connection := forgeConnectionNamed(t, service, testInstance)

	token, err := connection.Credentials.Token(t.Context(), connection.Host)
	if err != nil {
		t.Fatalf("Token: %v", err)
	}
	if token.Secret() != oauthRefreshed {
		t.Fatalf("Token = %q, want the refreshed access token", token.Secret())
	}

	provider.refuseRefresh = true
	if err = store.Save(t.Context(), service.tokenSlot(testInstance), stale); err != nil {
		t.Fatalf("Save: %v", err)
	}
	_, err = connection.Credentials.Token(t.Context(), connection.Host)
	if !errors.Is(err, forge.ErrNotConnected) || !errors.Is(err, oauthflow.ErrReconnect) {
		t.Fatalf("Token after a refused refresh = %v, want forge.ErrNotConnected joined with ErrReconnect", err)
	}
}

func forgeConnectionNamed(t *testing.T, service Service, name string) ForgeConnection {
	t.Helper()
	connections, err := service.ForgeConnections(t.Context())
	if err != nil {
		t.Fatalf("ForgeConnections: %v", err)
	}
	for _, connection := range connections {
		if connection.Name == name {
			return connection
		}
	}
	t.Fatalf("no forge connection named %q among %d", name, len(connections))
	return ForgeConnection{}
}

func (p *fakeOAuthProvider) refreshedBy() []string {
	p.refreshClientsMu.Lock()
	defer p.refreshClientsMu.Unlock()
	return append([]string(nil), p.refreshClients...)
}
