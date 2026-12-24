package host

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

const (
	relayTokenKind     = "tokkind"
	relayTokenEnv      = "TOKKIND_OAUTH_TOKEN"
	relayBaseURLEnv    = "TOKKIND_BASE_URL"
	relayConnection    = "tokkind:work"
	relayTokenPrefix   = "hsk_"
	relayAPIPath       = "/v1/messages"
	relayRequestHeader = "Authorization"
)

type recordingUpstream struct {
	mu     sync.Mutex
	bearer []string
}

func (u *recordingUpstream) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	u.mu.Lock()
	u.bearer = append(u.bearer, request.Header.Get(relayRequestHeader))
	u.mu.Unlock()
	writer.WriteHeader(http.StatusOK)
}

func (u *recordingUpstream) received() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.bearer...)
}

func registerTokenKind(t *testing.T, upstream string) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	plugin := testBackendPlugin(relayTokenKind)
	plugin.Declaration = &contracts.BackendDeclaration{
		Token:    contracts.TokenDeclaration{Env: relayTokenEnv, VaultPrefix: "tokkind-oauth", SetupCommand: []string{relayTokenKind, "setup-token"}},
		Gateway:  contracts.GatewayEnv{BaseURLEnv: relayBaseURLEnv, Provider: "tokkind-pool", Auth: contracts.GatewayAuthBearer},
		Upstream: contracts.UpstreamDeclaration{BaseURL: upstream, Auth: contracts.GatewayAuthBearer},
	}
	contracts.Default.Register(plugin)
	backendfixture.DeclarePool(&contracts.Default, backendfixture.Provider, contracts.UpstreamDeclaration{BaseURL: "https://api.testpool.example", Auth: contracts.GatewayAuthBearer})
}

func relaySession(t *testing.T, fx tokenFixture, proxy *keyproxy.Proxy) (map[string]string, func()) {
	t.Helper()
	env, release, err := relaySessionAs(t, fx, proxy, state.LocalPersonID)
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	return env, release
}

func relaySessionAs(t *testing.T, fx tokenFixture, proxy *keyproxy.Proxy, person string) (map[string]string, func(), error) {
	t.Helper()
	req := BackendRequest{Connection: relayConnection, AccountRoot: fx.accounts, Keys: proxy, Session: "s1", Person: person}
	return sessionEnv(t.Context(), clitext.NewMessages(), req, relayTokenKind, modelRoute{})
}

func TestConnectionTokenIsRefusedToAPersonItIsNotSharedWith(t *testing.T) {
	registerTokenKind(t, "https://api.tokkind.example")
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, relayConnection, tokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	proxy := relayTestProxy(t, nil)
	if _, _, err := relaySessionAs(t, fx, proxy, "ana"); !errors.Is(err, errConnectionNotShared) {
		t.Fatalf("err = %v, want errConnectionNotShared", err)
	}
	if n := proxy.RevokeConnection(relayConnection); n != 0 {
		t.Fatalf("grants left behind = %d, want 0", n)
	}
}

func TestConnectionTokenReachesTheUpstreamThroughTheProxyAndNeverTheSession(t *testing.T) {
	upstream := &recordingUpstream{}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	registerTokenKind(t, server.URL)
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, relayConnection, tokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	journal := newJournalSpy()
	proxy := relayTestProxy(t, journal)
	env, release := relaySession(t, fx, proxy)
	defer release()

	token := env[relayTokenEnv]
	if !strings.HasPrefix(token, relayTokenPrefix) {
		t.Fatalf("%s = %q, want a %s grant token", relayTokenEnv, token, relayTokenPrefix)
	}
	for name, value := range env {
		if strings.Contains(value, tokenSentinel) {
			t.Fatalf("session env %s carries the connection token in clear", name)
		}
	}
	if status := askProxy(t, env[relayBaseURLEnv]+relayAPIPath, token); status != http.StatusOK {
		t.Fatalf("call through the grant got %d, want 200", status)
	}
	if got := upstream.received(); len(got) != 1 || got[0] != "Bearer "+tokenSentinel {
		t.Fatalf("upstream Authorization = %q, want the connection token as Bearer", got)
	}
	calls := journal.awaitCalls(t, 1)
	if len(calls) != 1 || calls[0].Connection != relayConnection {
		t.Fatalf("journal = %+v, want one call under %s", calls, relayConnection)
	}
}

func TestConnectionTokenRouteEndsWhenTheConnectionIsRemoved(t *testing.T) {
	upstream := &recordingUpstream{}
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	registerTokenKind(t, server.URL)
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, relayConnection, tokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	proxy := relayTestProxy(t, nil)
	relay := &relayHub{}
	relay.attach(proxy, nil)
	env, release := relaySession(t, fx, proxy)
	defer release()

	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addConnectionFamilyForTest(reg, clitext.NewMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), fx.store, fx.catalog, relay); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Dispatch(WithLocalOperator(t.Context()), []string{"connection", "remove", relayConnection}); err != nil {
		t.Fatalf("connection remove: %v", err)
	}

	if status := askProxy(t, env[relayBaseURLEnv]+relayAPIPath, env[relayTokenEnv]); status != http.StatusUnauthorized {
		t.Fatalf("call after connection remove got %d, want 401", status)
	}
	if got := upstream.received(); len(got) != 0 {
		t.Fatalf("revoked call reached upstream with %q", got)
	}
}

func TestConnectionTokenWithoutADeclaredUpstreamStaysInTheSession(t *testing.T) {
	registerTokenKind(t, "")
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, relayConnection, tokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	env, release := relaySession(t, fx, relayTestProxy(t, nil))
	defer release()

	if env[relayTokenEnv] != tokenSentinel {
		t.Fatalf("%s = %q, want the raw token when no upstream is declared", relayTokenEnv, env[relayTokenEnv])
	}
	if _, routed := env[relayBaseURLEnv]; routed {
		t.Fatalf("%s is set without an upstream, want the gateway left alone", relayBaseURLEnv)
	}
}

func TestRawConnectionTokenIsRefusedToAPersonItIsNotSharedWith(t *testing.T) {
	registerTokenKind(t, "")
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, relayConnection, tokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	env, _, err := relaySessionAs(t, fx, relayTestProxy(t, nil), "ana")
	if !errors.Is(err, errConnectionNotShared) {
		t.Fatalf("err = %v, want errConnectionNotShared", err)
	}
	for name, value := range env {
		if strings.Contains(value, tokenSentinel) {
			t.Fatalf("refused session env %s carries the connection token", name)
		}
	}
}

func shareRelayConnection(t *testing.T, fx tokenFixture, level contracts.Level) BackendRequest {
	t.Helper()
	if err := fx.store.AddPerson(state.Person{ID: "ana", Name: "ana", Identities: []string{"ana"}}); err != nil {
		t.Fatal(err)
	}
	putShareTest(t, fx.store, relayConnection, level)
	return BackendRequest{Connection: relayConnection, AccountRoot: fx.accounts, Session: "s1", Person: "ana", Shares: newShareLedger(fx.store)}
}

func TestRawConnectionTokenIsRefusedBelowTheAdminLevel(t *testing.T) {
	registerTokenKind(t, "")
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, relayConnection, tokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	req := shareRelayConnection(t, fx, contracts.LevelRead)
	env, _, err := sessionEnv(t.Context(), clitext.NewMessages(), req, relayTokenKind, modelRoute{})
	if !errors.Is(err, errConnectionRawTokenLevel) {
		t.Fatalf("err = %v, want errConnectionRawTokenLevel", err)
	}
	for name, value := range env {
		if strings.Contains(value, tokenSentinel) {
			t.Fatalf("refused session env %s carries the connection token", name)
		}
	}
}

func TestRawConnectionTokenReachesAnAdminShare(t *testing.T) {
	registerTokenKind(t, "")
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, relayConnection, tokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	req := shareRelayConnection(t, fx, contracts.LevelAdmin)
	env, release, err := sessionEnv(WithLocalOperator(t.Context()), clitext.NewMessages(), req, relayTokenKind, modelRoute{})
	if err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}
	defer release()
	if env[relayTokenEnv] != tokenSentinel {
		t.Fatalf("%s = %q, want the raw token for an admin share", relayTokenEnv, env[relayTokenEnv])
	}
}

func TestTokenProbeIsRefusedToAPersonItIsNotSharedWith(t *testing.T) {
	registerTokenKind(t, "")
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, relayConnection, tokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	probed := false
	plugin := contracts.Plugin{
		Manifest: contracts.Manifest{Kind: relayTokenKind},
		Limits: func(context.Context, contracts.ProbeAccess) (contracts.LimitReport, error) {
			probed = true
			return contracts.LimitReport{}, nil
		},
	}
	req := BackendRequest{Connection: relayConnection, AccountRoot: fx.accounts, Session: "s1", Person: "ana", Shares: newShareLedger(fx.store)}
	if err := req.connectionTokenRefusal(WithLocalOperator(t.Context()), clitext.NewMessages(), plugin); !errors.Is(err, errConnectionNotShared) {
		t.Fatalf("err = %v, want errConnectionNotShared", err)
	}
	if probed {
		t.Fatal("the limits probe ran with a token the person holds no share of")
	}
}

func TestAConnectionWithoutTokenIsRefusedToAPersonItIsNotSharedWith(t *testing.T) {
	registerTokenKind(t, "")
	isolateTokenTest(t)
	req := BackendRequest{Connection: relayConnection, Session: "s1", Person: "ana"}
	if _, _, _, err := connectionTokenEnv(t.Context(), clitext.NewMessages(), req, relayTokenKind); !errors.Is(err, errConnectionNotShared) {
		t.Fatalf("err = %v, want errConnectionNotShared before any token read", err)
	}
}
