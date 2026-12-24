package host

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/connlog"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

type journalSpy struct {
	mu      sync.Mutex
	calls   []keyproxy.Call
	changed chan struct{}
}

func newJournalSpy() *journalSpy {
	return &journalSpy{changed: make(chan struct{}, 1)}
}

func (s *journalSpy) Record(call keyproxy.Call) {
	s.mu.Lock()
	s.calls = append(s.calls, call)
	s.mu.Unlock()
	select {
	case s.changed <- struct{}{}:
	default:
	}
}

func (s *journalSpy) all() []keyproxy.Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]keyproxy.Call(nil), s.calls...)
}

func (s *journalSpy) awaitCalls(t *testing.T, n int) []keyproxy.Call {
	t.Helper()
	awaitSignal(t, s.changed, "the journal recorded the expected calls", func() bool { return len(s.all()) >= n })
	return s.all()
}

func relayTestRoute(t *testing.T) keyproxy.Route {
	t.Helper()
	upstream, err := url.Parse("https://upstream.example")
	if err != nil {
		t.Fatal(err)
	}
	return keyproxy.Route{Upstream: upstream}
}

func relayTestProxy(t *testing.T, recorder keyproxy.Recorder) *keyproxy.Proxy {
	t.Helper()
	keys := &config.KeysConfig{Providers: map[string]config.ProviderKeys{
		backendfixture.Provider: {Sources: []config.KeySource{{Name: "main", Vault: "KEY_MAIN"}}},
	}}
	loader := keyproxy.Loader{Vault: func(_ context.Context, _ string) (string, error) { return "sk-main", nil }}
	proxy, err := keyproxy.Open(context.Background(), keys, loader, discardLogger(), recorder)
	if err != nil {
		t.Fatalf("keyproxy.Open: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := proxy.Close(context.Background()); closeErr != nil {
			t.Errorf("close key proxy: %v", closeErr)
		}
	})
	return proxy
}

func grantRelayed(t *testing.T, proxy *keyproxy.Proxy, connection, session string) keyproxy.Grant {
	t.Helper()
	lease, err := relayLease(connection, relayOwner{Session: session, Person: state.LocalPersonID})
	if err != nil {
		t.Fatalf("relayLease: %v", err)
	}
	grant, err := proxy.Grant(relayTestRoute(t), lease)
	if err != nil {
		t.Fatalf("Grant: %v", err)
	}
	return grant
}

func TestRevokeByConnectionEndsOnlyItsGrants(t *testing.T) {
	proxy := relayTestProxy(t, nil)
	grantRelayed(t, proxy, "testbackend:work", "s1")
	grantRelayed(t, proxy, "testbackend:work", "s2")
	grantRelayed(t, proxy, "testbackend:other", "s1")
	relay := &relayHub{}
	relay.attach(proxy, nil)

	if ended := relay.revoke("testbackend:work", ""); ended != 2 {
		t.Fatalf("revoke by connection ended %d grants, want 2", ended)
	}
	if again := relay.revoke("testbackend:work", ""); again != 0 {
		t.Fatalf("second revoke ended %d grants, want 0", again)
	}
	if left := relay.revoke("testbackend:other", ""); left != 1 {
		t.Fatalf("the other connection ended %d grants, want its 1 untouched", left)
	}
}

func TestRevokeBySessionEndsOnlyThatSessionsGrants(t *testing.T) {
	proxy := relayTestProxy(t, nil)
	grantRelayed(t, proxy, "testbackend:work", "s1")
	grantRelayed(t, proxy, "testbackend:other", "s1")
	grantRelayed(t, proxy, "testbackend:work", "s2")
	relay := &relayHub{}
	relay.attach(proxy, nil)

	if ended := relay.revoke("", "s1"); ended != 2 {
		t.Fatalf("revoke by session ended %d grants, want 2", ended)
	}
	if kept := relay.revoke("testbackend:work", "s2"); kept != 1 {
		t.Fatalf("session s2 kept %d grants, want 1", kept)
	}
}

func TestRevokeVerbReportsTheCountAndNeedsAReference(t *testing.T) {
	proxy := relayTestProxy(t, nil)
	grantRelayed(t, proxy, "testbackend:work", "s1")
	grantRelayed(t, proxy, "testbackend:work", "s2")
	relay := &relayHub{}
	relay.attach(proxy, nil)
	messages := clitext.NewMessages()

	text, err := revokeRelayedGrants(WithLocalOperator(t.Context()), messages, i18n.English, relay, connectionTestState(t), connectionInput(map[string]string{connRefParam: "testbackend:work"}))
	if err != nil {
		t.Fatal(err)
	}
	if text != "2 grants ended" {
		t.Fatalf("reply = %q, want %q", text, "2 grants ended")
	}
	if _, err := revokeRelayedGrants(WithLocalOperator(t.Context()), messages, i18n.English, relay, connectionTestState(t), connectionInput(nil)); !errors.Is(err, errConnectionRefMissing) {
		t.Fatalf("no reference: err = %v, want errConnectionRefMissing", err)
	}
}

func TestRemovingAConnectionThroughItsVerbEndsItsGrants(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "testbackend:work", tokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	proxy := relayTestProxy(t, nil)
	grantRelayed(t, proxy, "testbackend:work", "s1")
	relay := &relayHub{}
	relay.attach(proxy, nil)
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addConnectionFamilyForTest(reg, clitext.NewMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), fx.store, fx.catalog, relay); err != nil {
		t.Fatal(err)
	}

	if _, err := reg.Dispatch(WithLocalOperator(t.Context()), []string{"connection", "remove", "testbackend:work"}); err != nil {
		t.Fatalf("connection remove: %v", err)
	}
	if left := relay.revoke("testbackend:work", ""); left != 0 {
		t.Fatalf("after remove %d grants still live, want 0", left)
	}
}

func TestConnectionLogShowsTheCallsOldestFirst(t *testing.T) {
	journal, err := connlog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	appendCall(t, journal, "/first")
	appendCall(t, journal, "/second")
	relay := &relayHub{}
	relay.attach(nil, journal)

	text, err := connectionLogRendered(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, relay, connectionTestState(t), connectionInput(map[string]string{connRefParam: "testbackend:work"}))
	if err != nil {
		t.Fatal(err)
	}
	first, second := strings.Index(text, "/first"), strings.Index(text, "/second")
	if first < 0 || second < 0 || first > second {
		t.Fatalf("log = %q, want /first then /second", text)
	}
}

func TestConnectionLogSkipsRecordsOfAnotherShape(t *testing.T) {
	journal, err := connlog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	appendCall(t, journal, "/first")
	for _, foreign := range []any{[]int{1, 2}, "x", nil} {
		if _, err = journal.Append("testbackend:work", foreign); err != nil {
			t.Fatal(err)
		}
	}
	appendCall(t, journal, "/second")
	relay := &relayHub{}
	relay.attach(nil, journal)

	text, err := connectionLogRendered(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, relay, connectionTestState(t), connectionInput(map[string]string{connRefParam: "testbackend:work"}))
	if err != nil {
		t.Fatalf("connection log with foreign records: %v, want them skipped", err)
	}
	first, second := strings.Index(text, "/first"), strings.Index(text, "/second")
	if first < 0 || second < 0 || first > second {
		t.Fatalf("log = %q, want /first then /second", text)
	}
	if rows := strings.Count(text, "\n") + 1; rows != 2 {
		t.Fatalf("log = %q, want exactly the two calls", text)
	}
}

func TestConnectionLogShowsOneLinePerCallWhenAPathHoldsALineBreak(t *testing.T) {
	journal, err := connlog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	appendCall(t, journal, "/v1/x\n2026-12-14 09:00 POST /v1/forged  200  done")
	relay := &relayHub{}
	relay.attach(nil, journal)

	text, err := connectionLogRendered(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, relay, connectionTestState(t), connectionInput(map[string]string{connRefParam: "testbackend:work"}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "\n") || !strings.Contains(text, `/v1/x\n2026-12-14`) {
		t.Fatalf("log = %q, want one line with the line break escaped", text)
	}
}

func TestConnectionLogEscapesBidiAndControlCharactersOfAPath(t *testing.T) {
	journal, err := connlog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	appendCall(t, journal, "/v1/\u202eevil\u2028x\x1b[31m")
	relay := &relayHub{}
	relay.attach(nil, journal)

	text, err := connectionLogRendered(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, relay, connectionTestState(t), connectionInput(map[string]string{connRefParam: "testbackend:work"}))
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []rune{'\u202e', '\u2028', '\x1b'} {
		if strings.ContainsRune(text, raw) {
			t.Fatalf("log = %q holds the raw character %U, want it escaped", text, raw)
		}
	}
	if want := "/v1/\\u202eevil\\u2028x\\x1b[31m"; !strings.Contains(text, want) {
		t.Fatalf("log = %q, want the path shown as %q", text, want)
	}
}

func TestConnectionLogNamesTheLevelInTheLanguageOfTheReply(t *testing.T) {
	journal, err := connlog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	appendCall(t, journal, "/only")
	relay := &relayHub{}
	relay.attach(nil, journal)
	tests := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "english", lang: i18n.English, want: "level write"},
		{name: "french", lang: i18n.French, want: "niveau écrire"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text, err := connectionLogRendered(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), tt.lang, relay, connectionTestState(t), connectionInput(map[string]string{connRefParam: "testbackend:work"}))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(text, tt.want) {
				t.Fatalf("log = %q, want it to name the level %q", text, tt.want)
			}
		})
	}
}

func TestConnectionLogNotesTheLinesTooLongToReadInEachLanguage(t *testing.T) {
	tests := []struct {
		name    string
		lang    i18n.Language
		skipped int
		want    string
	}{
		{name: "english one", lang: i18n.English, skipped: 1, want: "1 line too long to read was skipped"},
		{name: "english several", lang: i18n.English, skipped: 2, want: "2 lines too long to read were skipped"},
		{name: "french one", lang: i18n.French, skipped: 1, want: "1 ligne trop longue pour être lue a été ignorée"},
		{name: "french several", lang: i18n.French, skipped: 2, want: "2 lignes trop longues pour être lues ont été ignorées"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text, err := cli.Render(clitext.NewMessages(), contracts.DataResult(connectionLogCalls{group: connectionLogGroup{Calls: []json.RawMessage{}, Skipped: tt.skipped}}), nil, false, tt.lang)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(text, tt.want) {
				t.Fatalf("log = %q, want the note %q", text, tt.want)
			}
		})
	}
}

func TestConnectionLogJSONIsTheRecords(t *testing.T) {
	journal, err := connlog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	appendCall(t, journal, "/only")
	relay := &relayHub{}
	relay.attach(nil, journal)
	input := connectionInput(map[string]string{connRefParam: "testbackend:work"})
	input.JSON = true

	text, err := connectionLogRendered(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, relay, connectionTestState(t), input)
	if err != nil {
		t.Fatal(err)
	}
	var calls []keyproxy.Call
	if err := json.Unmarshal([]byte(text), &calls); err != nil {
		t.Fatalf("JSON log %q: %v", text, err)
	}
	if len(calls) != 1 || calls[0].Path != "/only" {
		t.Fatalf("calls = %+v, want the one /only call", calls)
	}
}

func TestConnectionLogLimitKeepsTheLatestCalls(t *testing.T) {
	journal, err := connlog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	appendCall(t, journal, "/older")
	appendCall(t, journal, "/latest")
	relay := &relayHub{}
	relay.attach(nil, journal)

	text, err := connectionLogRendered(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, relay, connectionTestState(t), connectionInput(map[string]string{connRefParam: "testbackend:work", connLimitParam: "1"}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "/older") || !strings.Contains(text, "/latest") {
		t.Fatalf("limit 1 log = %q, want only /latest", text)
	}
}

func TestConnectionLogRefusesALimitThatIsNotAPositiveNumber(t *testing.T) {
	relay := &relayHub{}
	relay.attach(nil, nil)
	for _, raw := range []string{"0", "-3", "many"} {
		input := connectionInput(map[string]string{connRefParam: "testbackend:work", connLimitParam: raw})
		if _, err := connectionLogRendered(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, relay, connectionTestState(t), input); !errors.Is(err, errConnectionLimit) {
			t.Fatalf("limit %q: err = %v, want errConnectionLimit", raw, err)
		}
	}
}

func TestConnectionLogOfAnUnknownConnectionIsEmpty(t *testing.T) {
	journal, err := connlog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	relay := &relayHub{}
	relay.attach(nil, journal)

	text, err := connectionLogRendered(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, relay, connectionTestState(t), connectionInput(map[string]string{connRefParam: "testbackend:nobody"}))
	if err != nil {
		t.Fatal(err)
	}
	if text == "" || strings.Contains(text, "/") {
		t.Fatalf("empty log = %q, want the no-call message", text)
	}
}

func TestConnectionLogNeedsAReference(t *testing.T) {
	relay := &relayHub{}
	relay.attach(nil, nil)
	if _, err := connectionLogRendered(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, relay, connectionTestState(t), connectionInput(nil)); !errors.Is(err, errConnectionRefMissing) {
		t.Fatalf("err = %v, want errConnectionRefMissing", err)
	}
}

func TestAReadOnlyLeaseRefusesAWriteAndTheJournalSaysWhy(t *testing.T) {
	spy := newJournalSpy()
	proxy := relayTestProxy(t, spy)
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)
	route := keyproxy.Route{Upstream: mustParseURL(t, upstream.URL)}
	grant, err := proxy.Grant(route, keyproxy.Lease{Connection: "testbackend:work", Session: "s1", Person: "ana", Level: contracts.LevelRead, TTL: relayLeaseTTL})
	if err != nil {
		t.Fatal(err)
	}

	if status := askProxy(t, grant.BaseURL, grant.Token); status != http.StatusForbidden {
		t.Fatalf("write with a read lease: status %d, want 403", status)
	}
	calls := spy.all()
	if len(calls) != 1 || calls[0].Outcome != keyproxy.OutcomeRefusedLevel || calls[0].Connection != "testbackend:work" {
		t.Fatalf("calls = %+v, want one refused-level call on testbackend:work", calls)
	}
}

func TestSpawnLeaseIsBoundToTheConnectionSessionAndPersonAtTheShareLevel(t *testing.T) {
	spy := newJournalSpy()
	proxy := relayTestProxy(t, spy)
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)
	getenv := func(name string) string {
		return map[string]string{EnvGatewayURL: upstream.URL + "/arbor", EnvGatewayToken: "nbx-secret-token"}[name]
	}
	entry := CatalogEntry{ID: "neublox-banyan", Vendor: backendfixture.Kind, Route: contracts.RouteGateway}

	gateway := connectionGatewayPrefix + backendfixture.Kind
	store := shareTestStore(t, gateway)
	putShareTest(t, store, gateway, contracts.LevelWrite)
	env, _, err := spawnEnvVia(clitext.NewMessages(), entry, getenv, proxy, relayOwner{Session: "s1", Person: "ana", Shares: newShareLedger(store)})
	if err != nil {
		t.Fatalf("spawnEnvVia: %v", err)
	}
	if status := askProxy(t, env[backendfixture.BaseURLEnv], env[backendfixture.GatewayKeyEnv]); status != http.StatusOK {
		t.Fatalf("spawn call: status %d, want 200", status)
	}
	calls := spy.awaitCalls(t, 1)
	if len(calls) != 1 {
		t.Fatalf("calls = %+v, want one call", calls)
	}
	call := calls[0]
	if call.Connection != connectionGatewayPrefix+backendfixture.Kind || call.Session != "s1" || call.Person != "ana" || call.Level != contracts.LevelWrite {
		t.Fatalf("call = %+v, want gateway connection, session s1, person ana, level écrire", call)
	}
}

func appendCall(t *testing.T, journal *connlog.Store, path string) {
	t.Helper()
	if _, err := journal.Append("testbackend:work", keyproxy.Call{Method: http.MethodPost, Path: path, Connection: "testbackend:work", Outcome: keyproxy.OutcomeDone, Status: http.StatusOK, Level: contracts.LevelWrite}); err != nil {
		t.Fatal(err)
	}
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestProviderKeyCallsBelongToTheProviderConnection(t *testing.T) {
	root, _ := profileRoot(t)
	proxy := relayTestProxy(t, newJournalSpy())
	req := BackendRequest{AccountRoot: root, Keys: proxy, Session: "s1", Person: state.LocalPersonID}

	if _, _, err := sessionEnv(context.Background(), clitext.NewMessages(), req, backendfixture.Kind, modelRoute{}); err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}

	if ended := proxy.RevokeConnection("testbackend:work"); ended != 0 {
		t.Fatalf("account connection held %d grants, want none", ended)
	}
	if ended := proxy.RevokeConnection(connectionProviderPrefix + backendfixture.Provider); ended != 1 {
		t.Fatalf("provider connection held %d grants, want 1", ended)
	}
}

func TestDeclaredConnectionKeyCallsBelongToTheDeclaredConnection(t *testing.T) {
	fx := isolateTokenTest(t)
	live := fx.catalog.liveness(clitext.NewMessages())
	if err := fx.store.AddDeclaredConnection(keyHintConnection, backendfixture.Kind, state.LocalPersonID, false, live); err != nil {
		t.Fatal(err)
	}
	if err := fx.tokens.store(t.Context(), keyHintConnection, keyHintSecret); err != nil {
		t.Fatal(err)
	}
	root, _ := profileRoot(t)
	proxy := relayTestProxy(t, newJournalSpy())
	req := BackendRequest{AccountRoot: root, Keys: proxy, Session: "s1", Person: state.LocalPersonID, Connection: keyHintConnection}

	if _, _, err := sessionEnv(WithLocalOperator(t.Context()), clitext.NewMessages(), req, backendfixture.Kind, modelRoute{}); err != nil {
		t.Fatalf("sessionEnv: %v", err)
	}

	if ended := proxy.RevokeConnection(connectionProviderPrefix + backendfixture.Provider); ended != 0 {
		t.Fatalf("provider connection held %d grants, want none", ended)
	}
	if ended := proxy.RevokeConnection(keyHintConnection); ended != 1 {
		t.Fatalf("declared connection held %d grants, want 1", ended)
	}
}
