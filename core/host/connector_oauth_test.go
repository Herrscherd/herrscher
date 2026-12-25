//go:build !windows

package host

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const oauthAddSubject = "alpha add box --kind oauth --agents read"

type oauthProvider struct {
	server        *httptest.Server
	refuseRefresh atomic.Bool
	refuseRevoke  atomic.Bool
	refreshStatus atomic.Int32
}

func newOAuthProvider(t *testing.T) *oauthProvider {
	t.Helper()
	provider := &oauthProvider{}
	mux := http.NewServeMux()
	mux.HandleFunc("/authorize", func(writer http.ResponseWriter, request *http.Request) {
		target := request.URL.Query().Get("redirect_uri") + "?" + url.Values{"code": {"good-code"}, "state": {request.URL.Query().Get("state")}}.Encode()
		http.Redirect(writer, request, target, http.StatusFound)
	})
	mux.HandleFunc("/token", func(writer http.ResponseWriter, request *http.Request) {
		if request.PostFormValue("grant_type") == "refresh_token" && provider.refreshStatus.Load() != 0 {
			http.Error(writer, `{"error":"temporarily_unavailable"}`, int(provider.refreshStatus.Load()))
			return
		}
		if request.PostFormValue("grant_type") == "refresh_token" && provider.refuseRefresh.Load() {
			http.Error(writer, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		if _, err := writer.Write([]byte(`{"access_token":"AT-host","refresh_token":"RT-host","expires_in":3600}`)); err != nil {
			t.Errorf("the token answer could not be written: %v", err)
		}
	})
	mux.HandleFunc("/revoke", func(writer http.ResponseWriter, _ *http.Request) {
		if provider.refuseRevoke.Load() {
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		writer.WriteHeader(http.StatusOK)
	})
	provider.server = httptest.NewTLSServer(mux)
	t.Cleanup(provider.server.Close)
	return provider
}

func (p *oauthProvider) endpoint() contracts.OAuthEndpoint {
	return contracts.OAuthEndpoint{AuthURL: p.server.URL + "/authorize", TokenURL: p.server.URL + "/token", RevocationURL: p.server.URL + "/revoke", ClientID: "client-test"}
}

func (p *oauthProvider) linkIn(text string) string {
	start := strings.Index(text, p.server.URL+"/authorize")
	if start < 0 {
		return ""
	}
	end := strings.IndexAny(text[start:], " \n\t")
	if end < 0 {
		return text[start:]
	}
	return text[start : start+end]
}

type memoryOAuthTokens struct {
	mu    sync.Mutex
	slots map[string]oauthflow.Tokens
}

func newMemoryOAuthTokens() *memoryOAuthTokens {
	return &memoryOAuthTokens{slots: make(map[string]oauthflow.Tokens)}
}

func (m *memoryOAuthTokens) Load(_ context.Context, slot string) (oauthflow.Tokens, error) {
	tokens, held := m.lookup(slot)
	if !held {
		return oauthflow.Tokens{}, oauthflow.ErrNoTokens
	}
	return tokens, nil
}

func (m *memoryOAuthTokens) Save(_ context.Context, slot string, tokens oauthflow.Tokens) error {
	m.put(slot, tokens)
	return nil
}

func (m *memoryOAuthTokens) Forget(_ context.Context, slot string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.slots, slot)
	return nil
}

func (m *memoryOAuthTokens) lookup(slot string) (oauthflow.Tokens, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tokens, held := m.slots[slot]
	return tokens, held
}

func (m *memoryOAuthTokens) put(slot string, tokens oauthflow.Tokens) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.slots[slot] = tokens
}

func (m *memoryOAuthTokens) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.slots)
}

func newOAuthAddRig(t *testing.T, provider *oauthProvider) (connRig, *memoryOAuthTokens) {
	t.Helper()
	return newOAuthAddRigOwnedBy(t, provider, authz.LocalPersonID)
}

func newOAuthAddRigOwnedBy(t *testing.T, provider *oauthProvider, person string) (connRig, *memoryOAuthTokens) {
	t.Helper()
	fake := connectorstest.New(t, "alpha")
	fake.UseOAuth(provider.endpoint())
	tokens := newMemoryOAuthTokens()
	rig := newConnectorRigServed(t, fake.Connector(), connectors.Instance{Name: "existing", Kind: connectorstest.KindLinked}, person, config.PluginWritesAllow, func(service connectors.Service) connectors.Service {
		return service.WithTokenStore(tokens).WithOAuthClient(provider.server.Client())
	})
	rig.fake = fake
	return rig, tokens
}

func browse(t *testing.T, client *http.Client, link string) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, link, http.NoBody)
	if err != nil {
		t.Fatalf("authorization link: %v", err)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("the browser could not reach the authorization link: %v", err)
	}
	if closeErr := response.Body.Close(); closeErr != nil {
		t.Fatalf("close: %v", closeErr)
	}
}

func assertLinkStaysOffTheSession(t *testing.T, rig connRig, provider *oauthProvider, call connCall) {
	t.Helper()
	if strings.Contains(call.out, provider.server.URL) || strings.Contains(call.out, "AT-host") {
		t.Fatalf("the agent's result holds the link or a token: %q", call.out)
	}
	if plain := strings.Join(rig.gateway.plainGateway.received(), "\n"); strings.Contains(plain, provider.server.URL) {
		t.Fatalf("the link went through a port a session reads back: %q", plain)
	}
	if events := strings.Join(rig.events.all(), "\n"); strings.Contains(events, provider.server.URL) {
		t.Fatalf("the events of the session hold the link: %q", events)
	}
	transcript := state.ReadTranscript(discardLogger(), state.TranscriptPath(rig.partDir, "s1"), 0)
	if raw, err := json.Marshal(transcript); err != nil || strings.Contains(string(raw), provider.server.URL) {
		t.Fatalf("the transcript that session log and session history read holds the link: %s, %v", raw, err)
	}
}

func TestAnOAuthAddFromASessionSendsItsLinkOnlyToTheOperator(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, tokens := newOAuthAddRig(t, provider)
	ledger := filepath.Join(rig.catalog.Dir(), connectors.OperatorPostsFile)
	writes := watchLedgerWrites(rig)

	done := rig.callAsync(WithLocalOperator(t.Context()), t, "alpha", "add", "box", "--kind", "oauth", "--agents", "read")
	rig.allowOnly(t, oauthAddSubject)
	awaitSignal(t, writes.changed, "the link to be noted with its message", writes.linkNoted())
	private, _ := rig.gateway.operatorPosts()
	if len(private) != 1 {
		t.Fatalf("operator posts before the browser answers = %q, want the link once", private)
	}
	browse(t, provider.server.Client(), provider.linkIn(private[0]))
	call := <-done
	if call.err != nil {
		t.Fatalf("the oauth add failed: %v", call.err)
	}

	assertLinkStaysOffTheSession(t, rig, provider, call)
	private, withdrawn := rig.gateway.operatorPosts()
	if len(private) != 1 || !strings.HasPrefix(private[0], "chat: ") || !strings.Contains(private[0], provider.server.URL+"/authorize") {
		t.Fatalf("operator posts = %q, want the link posted once for the operator alone", private)
	}
	if len(withdrawn) != 1 || withdrawn[0] != "private-1" {
		t.Fatalf("withdrawn = %v, want the link post withdrawn once the sign in ended", withdrawn)
	}
	if _, err := os.Stat(ledger); !os.IsNotExist(err) {
		t.Fatalf("the ledger still notes a link after the sign in ended: %v", err)
	}
	if held, _ := tokens.lookup(connectorTokenSlot("box")); held.AccessToken != "AT-host" || held.RefreshToken != "RT-host" {
		t.Fatalf("the vault holds %v, want the tokens of the sign in", held)
	}
	drive, err := rig.catalog.Find("box")
	if err != nil || drive.Kind != "oauth" || drive.Default != connectors.AccessRead {
		t.Fatalf("Find(box) = %+v, %v, want the oauth instance with read access", drive, err)
	}
}

func TestAnOAuthAddWithDefaultMakesTheSessionOwnersConnectionTheDefault(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, _ := newOAuthAddRigOwnedBy(t, provider, "sam")
	writes := watchLedgerWrites(rig)

	done := rig.callAsync(t.Context(), t, "alpha", "add", "box", "--kind", "oauth", "--agents", "read", "--default")
	rig.allowOnly(t, oauthAddSubject+" --default")
	awaitSignal(t, writes.changed, "the link to be noted with its message", writes.linkNoted())
	private, _ := rig.gateway.operatorPosts()
	browse(t, provider.server.Client(), provider.linkIn(private[0]))
	call := <-done
	if call.err != nil {
		t.Fatalf("the oauth add with --default failed: %v", call.err)
	}

	catalog := connectionTestCatalog(t)
	catalog.partDir = rig.partDir
	catalog.families = func() []string { return []string{"alpha"} }
	owner, isDefault := "", false
	for _, row := range connectionRowsOf(t, catalog, rig.store) {
		if row.ID == "alpha:box" {
			owner, isDefault = row.Owner, row.Default
		}
	}
	if owner != "sam" || !isDefault {
		t.Fatalf("alpha:box has owner %q and default %v in connection list, want owner sam and the default", owner, isDefault)
	}
	listing, err := dispatchText(WithLocalOperator(t.Context()), connectionTestRegistry(t, rig.store, catalog, &relayHub{}, nil), []string{nsConnection, "list", "--json"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(listing, "alpha:box") || strings.Contains(listing, "AT-host") || strings.Contains(listing, "RT-host") {
		t.Fatalf("connection list = %s, want alpha:box and no token", listing)
	}
}

func connectorTokenSlot(instance string) string {
	return "oauth.alpha." + instance
}

func refuseOAuthAddByOperator(t *testing.T, rig connRig, session string) {
	t.Helper()
	done := rig.callAsync(t.Context(), t, "alpha", "add", "box", "--kind", "oauth", "--agents", "read")
	pending := onlyPending(t, rig.approvals)
	if pending.Request.Subject != oauthAddSubject {
		t.Fatalf("%s: pending = %+v, want the add put to the operator", session, pending)
	}
	answerApproval(rig.approvals, pending.ID, approval.Deny)
	if call := <-done; call.err == nil {
		t.Fatalf("%s: a refused oauth add reported success: %q", session, call.out)
	}
}

func TestAnOAuthAddIsRefusedUnlessTheOperatorAllowsIt(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, tokens := newOAuthAddRig(t, provider)
	refuseOAuthAddByOperator(t, rig, "an agent session")
	if _, err := rig.store.SetRole("session:s1", "steward", ""); err != nil {
		t.Fatal(err)
	}
	refuseOAuthAddByOperator(t, rig, "a steward session")
	if runs := rig.fake.SignIns(); len(runs) != 0 {
		t.Fatalf("a refused oauth add ran a sign in: %d", len(runs))
	}
	if tokens.count() != 0 {
		t.Fatalf("a refused oauth add stored tokens: %d slots", tokens.count())
	}
	if private, _ := rig.gateway.operatorPosts(); len(private) != 0 {
		t.Fatalf("a refused oauth add posted a link: %q", private)
	}
	rig.noInstance(t, "box")
}

func TestAnOAuthAddIsRefusedForAHumanWhoMayNotAsk(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, _ := newOAuthAddRig(t, provider)
	claims := []struct{ principal, role string }{{"device:0123", "viewer"}, {"chat:1", "member"}}
	for _, claim := range claims {
		if _, err := rig.store.SetRole(claim.principal, claim.role, ""); err != nil {
			t.Fatal(err)
		}
		ctx := contracts.WithPrincipal(t.Context(), claim.principal)
		if _, err := rig.hub.authorize(ctx, []string{"alpha", "add", "box", "--kind", "oauth", "--agents", "read"}); err == nil {
			t.Fatalf("%s as %s: an oauth add was admitted", claim.principal, claim.role)
		}
		if pending := rig.approvals.Waiting(); len(pending) != 0 {
			t.Fatalf("%s as %s: the operator was asked about an oauth add: %+v", claim.principal, claim.role, pending)
		}
	}
	if runs := rig.fake.SignIns(); len(runs) != 0 {
		t.Fatalf("a refused role ran a sign in: %d", len(runs))
	}
	if private, _ := rig.gateway.operatorPosts(); len(private) != 0 {
		t.Fatalf("a refused role posted a link: %q", private)
	}
}

func TestAnOAuthAddIsRefusedWhenNoGatewayKeepsTheLinkFromTheSession(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, _ := newOAuthAddRig(t, provider)
	plain := &plainGateway{}
	rig.sessions.register("s1", startedSessionDriver(t, "s1", []contracts.GatewaySet{{Gateway: contracts.Degrade(plain)}}))

	out, err := rig.dispatch(t, "alpha", "add", "box", "--kind", "oauth")
	if err == nil || !strings.Contains(err.Error(), "nowhere safe") {
		t.Fatalf("alpha add = %q, %v, want a refusal naming why the link cannot be sent", out, err)
	}
	if pending := rig.approvals.Waiting(); len(pending) != 0 {
		t.Fatalf("the operator was asked about a sign in whose link could not be sent: %+v", pending)
	}
	if got := strings.Join(plain.received(), "\n"); strings.Contains(got, provider.server.URL) {
		t.Fatalf("the link reached a gateway that cannot keep it from the session: %q", got)
	}
}

func TestARefusedRefreshAsksToSignInAgainAndKeepsTheOtherInstances(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, tokens := newOAuthAddRig(t, provider)
	for _, name := range []string{"revoked", "fine"} {
		if err := rig.catalog.Add(t.Context(), connectors.Instance{Name: name, Kind: "oauth", Default: connectors.AccessRead}, nil, ""); err != nil {
			t.Fatalf("Add(%s): %v", name, err)
		}
		rig.fake.Put(t, name, "notes.md", "kept")
	}
	tokens.put(connectorTokenSlot("revoked"), oauthflow.Tokens{AccessToken: "AT-old", RefreshToken: "RT-old"})
	tokens.put(connectorTokenSlot("fine"), oauthflow.Tokens{AccessToken: "AT-live", RefreshToken: "RT-live", Expiry: time.Now().Add(time.Hour)})
	provider.refuseRefresh.Store(true)

	out, err := rig.dispatch(t, "alpha", "ls", "revoked")
	if err == nil {
		t.Fatalf("ls of the refused instance = %q, want an error asking for a new sign in", out)
	}
	awaitSignal(t, rig.gateway.changes(), "the operator is told to sign the revoked instance in again", func() bool {
		return strings.Contains(strings.Join(rig.gateway.received(), "\n"), "alpha remove revoked")
	})
	if _, held := tokens.lookup(connectorTokenSlot("revoked")); held {
		t.Fatal("the tokens of the refused instance are still held")
	}
	if _, err := rig.dispatch(t, "alpha", "ls", "fine"); err != nil {
		t.Fatalf("ls of the other instance: %v", err)
	}
	if held, _ := tokens.lookup(connectorTokenSlot("fine")); held.AccessToken != "AT-live" {
		t.Fatalf("the other instance's tokens changed: %v", held)
	}
}

func TestTheListMarksAnInstanceToReconnectOnlyAfterARealRefusal(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, tokens := newOAuthAddRig(t, provider)
	for _, name := range []string{"revoked", "fine"} {
		if err := rig.catalog.Add(t.Context(), connectors.Instance{Name: name, Kind: "oauth", Default: connectors.AccessRead}, nil, ""); err != nil {
			t.Fatalf("Add(%s): %v", name, err)
		}
	}
	tokens.put(connectorTokenSlot("revoked"), oauthflow.Tokens{AccessToken: "AT-old", RefreshToken: "RT-old"})
	tokens.put(connectorTokenSlot("fine"), oauthflow.Tokens{AccessToken: "AT-live", RefreshToken: "RT-live", Expiry: time.Now().Add(time.Hour)})
	provider.refuseRefresh.Store(true)

	before, err := rig.dispatch(t, "alpha", "list")
	if err != nil {
		t.Fatalf("list before the refusal: %v", err)
	}
	if strings.Contains(before, "reconnect") {
		t.Fatalf("list marks an instance before any refusal: %q", before)
	}
	if _, err = rig.dispatch(t, "alpha", "ls", "revoked"); err == nil {
		t.Fatal("ls of the refused instance succeeded")
	}
	after, err := rig.dispatch(t, "alpha", "list")
	if err != nil {
		t.Fatalf("list after the refusal: %v", err)
	}
	marked := make(map[string]bool)
	for _, line := range strings.Split(after, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 {
			marked[fields[0]] = strings.Contains(line, "reconnect")
		}
	}
	if !marked["revoked"] {
		t.Fatalf("list after the refusal = %q, want revoked marked to reconnect", after)
	}
	if marked["fine"] {
		t.Fatalf("list after the refusal = %q, the healthy instance is marked to reconnect", after)
	}
}

func TestATransientRefreshFailureKeepsTheTokensAndTellsNobody(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, tokens := newOAuthAddRig(t, provider)
	if err := rig.catalog.Add(t.Context(), connectors.Instance{Name: "flaky", Kind: "oauth", Default: connectors.AccessRead}, nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	rig.fake.Put(t, "flaky", "notes.md", "kept")
	tokens.put(connectorTokenSlot("flaky"), oauthflow.Tokens{AccessToken: "AT-old", RefreshToken: "RT-kept"})
	provider.refreshStatus.Store(http.StatusServiceUnavailable)

	if _, err := rig.dispatch(t, "alpha", "ls", "flaky"); err == nil {
		t.Fatal("ls during a provider outage succeeded")
	}
	if held, _ := tokens.lookup(connectorTokenSlot("flaky")); held.RefreshToken != "RT-kept" {
		t.Fatalf("the tokens after a transient failure = %v, want them kept", held)
	}
	if received := strings.Join(rig.gateway.received(), "\n"); strings.Contains(received, "alpha remove flaky") {
		t.Fatalf("the operator was told to sign in again after a transient failure: %q", received)
	}
	listed, err := rig.dispatch(t, "alpha", "list")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if strings.Contains(listed, "reconnect") {
		t.Fatalf("list marks an instance whose tokens are kept: %q", listed)
	}
}

func TestAnUnnamedRefusalKeepsTheTokensAndWarnsTheOperatorOnce(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, tokens := newOAuthAddRig(t, provider)
	if err := rig.catalog.Add(t.Context(), connectors.Instance{Name: "walled", Kind: "oauth", Default: connectors.AccessRead}, nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	rig.fake.Put(t, "walled", "notes.md", "kept")
	tokens.put(connectorTokenSlot("walled"), oauthflow.Tokens{AccessToken: "AT-old", RefreshToken: "RT-kept"})
	provider.refreshStatus.Store(http.StatusForbidden)

	if _, err := rig.dispatch(t, "alpha", "ls", "walled"); err == nil {
		t.Fatal("ls under an unnamed refusal succeeded")
	}
	held, _ := tokens.lookup(connectorTokenSlot("walled"))
	if held.RefreshToken != "RT-kept" || !held.NeedsSignIn {
		t.Fatalf("the tokens after an unnamed refusal = %v, want them kept and marked to sign in again", held)
	}
	if _, err := rig.dispatch(t, "alpha", "ls", "walled"); err == nil {
		t.Fatal("second ls of the marked instance succeeded")
	}
	awaitSignal(t, rig.gateway.changes(), "the operator is warned about the walled instance", func() bool {
		return strings.Contains(strings.Join(rig.gateway.received(), "\n"), "alpha remove walled")
	})
	warnings := strings.Count(strings.Join(rig.gateway.received(), "\n"), "alpha remove walled")
	if warnings != 1 {
		t.Fatalf("the operator was warned %d times, want once", warnings)
	}
	listed, err := rig.dispatch(t, "alpha", "list")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if !strings.Contains(listed, "reconnect") {
		t.Fatalf("list does not mark the unnamed refusal to reconnect: %q", listed)
	}
}

func addOAuthInstance(t *testing.T, rig connRig, name string) {
	t.Helper()
	if err := rig.catalog.Add(t.Context(), connectors.Instance{Name: name, Kind: "oauth", Default: connectors.AccessRead}, nil, ""); err != nil {
		t.Fatalf("Add(%s): %v", name, err)
	}
}

func removeOAuthInstance(t *testing.T, rig connRig) (string, error) {
	t.Helper()
	done := rig.callAsync(WithLocalOperator(t.Context()), t, "alpha", "remove", "box")
	rig.allowOnly(t, "alpha remove box")
	call := <-done
	return call.out, call.err
}

func revocationFailureReplies(instance string) []string {
	messages := clitext.NewMessages()
	params := clitext.Params{clitext.ParamInstance: instance}
	var texts []string
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		texts = append(texts, messages.For(lang).Text(clitext.HostFaultConnectorRevocationUnconfirmed, params))
	}
	return texts
}

func removalReplies(t *testing.T, instance string) ([]string, []string) {
	t.Helper()
	messages := clitext.NewMessages()
	params := clitext.Params{clitext.ParamInstance: instance}
	var plain, unconfirmed []string
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		text := messages.For(lang)
		plain = append(plain, text.Text(clitext.HostConnectorRemoved, params))
		unconfirmed = append(unconfirmed, text.Text(clitext.HostConnectorRemovedUnconfirmed, params))
	}
	return plain, unconfirmed
}

func containsAny(text string, candidates []string) bool {
	for _, candidate := range candidates {
		if strings.Contains(text, candidate) {
			return true
		}
	}
	return false
}

func TestRemovingAnOAuthInstanceWarnsWhenTheProviderDoesNotConfirmTheRevocation(t *testing.T) {
	provider := newOAuthProvider(t)
	provider.refuseRevoke.Store(true)
	rig, tokens := newOAuthAddRig(t, provider)
	addOAuthInstance(t, rig, "box")
	tokens.put(connectorTokenSlot("box"), oauthflow.Tokens{AccessToken: "AT-box", RefreshToken: "RT-box"})

	out, err := removeOAuthInstance(t, rig)
	if err != nil {
		t.Fatalf("alpha remove box = %v, want the instance removed", err)
	}
	if _, unconfirmed := removalReplies(t, "box"); !containsAny(out, unconfirmed) {
		t.Fatalf("alpha remove box answered %q, want the warning that the provider did not confirm the revocation", out)
	}
	if _, held := tokens.lookup(connectorTokenSlot("box")); held {
		t.Fatal("the tokens of the removed instance are still held")
	}
}

func TestRemovingAnOAuthInstanceReportsAConfirmedRevocation(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, tokens := newOAuthAddRig(t, provider)
	addOAuthInstance(t, rig, "box")
	tokens.put(connectorTokenSlot("box"), oauthflow.Tokens{AccessToken: "AT-box", RefreshToken: "RT-box"})

	out, err := removeOAuthInstance(t, rig)
	if err != nil {
		t.Fatalf("alpha remove box = %v, want the instance removed", err)
	}
	if plain, unconfirmed := removalReplies(t, "box"); !containsAny(out, plain) || containsAny(out, unconfirmed) {
		t.Fatalf("alpha remove box answered %q, want the plain disconnection without a warning", out)
	}
	if _, held := tokens.lookup(connectorTokenSlot("box")); held {
		t.Fatal("the tokens of the removed instance are still held")
	}
}

func TestTheLinkIsNotedBeforeItIsSentToTheOperator(t *testing.T) {
	provider := newOAuthProvider(t)
	rig, _ := newOAuthAddRig(t, provider)
	ledger := filepath.Join(rig.catalog.Dir(), connectors.OperatorPostsFile)
	writes := watchLedgerWrites(rig)
	noted := make(chan string, 1)
	rig.gateway.beforeSend = func() {
		raw, err := os.ReadFile(ledger)
		if err != nil && !os.IsNotExist(err) {
			t.Errorf("the ledger could not be read before the send: %v", err)
		}
		select {
		case noted <- string(raw):
		default:
		}
	}

	done := rig.callAsync(t.Context(), t, "alpha", "add", "box", "--kind", "oauth", "--agents", "read")
	rig.allowOnly(t, oauthAddSubject)
	before := <-noted
	if !strings.Contains(before, `"conversation"`) || !strings.Contains(before, `"message":""`) {
		t.Fatalf("the ledger when the link is sent = %q, want the conversation noted before the send", before)
	}
	awaitSignal(t, writes.changed, "the link to be noted with its message", writes.linkNoted())
	private, _ := rig.gateway.operatorPosts()
	browse(t, provider.server.Client(), provider.linkIn(private[0]))
	if call := <-done; call.err != nil {
		t.Fatalf("the oauth add failed: %v", call.err)
	}
}

func TestRemovingAnOAuthInstanceKeepsTheWarningWhenItFailsAndWhenItIsRunAgain(t *testing.T) {
	provider := newOAuthProvider(t)
	provider.refuseRevoke.Store(true)
	rig, tokens := newOAuthAddRig(t, provider)
	addOAuthInstance(t, rig, "box")
	tokens.put(connectorTokenSlot("box"), oauthflow.Tokens{AccessToken: "AT-box", RefreshToken: "RT-box"})
	rig.fake.SetForgetBroken(true)

	out, err := removeOAuthInstance(t, rig)
	if err == nil {
		t.Fatalf("the first alpha remove box answered %q, want the failure that asks to run remove again", out)
	}
	if !containsAny(err.Error(), revocationFailureReplies("box")) {
		t.Fatalf("the first alpha remove box failed with %q, want the instruction to revoke the tokens at the provider and run remove again", err)
	}

	rig.fake.SetForgetBroken(false)
	out, err = removeOAuthInstance(t, rig)
	if err != nil {
		t.Fatalf("the second alpha remove box = %v, want the instance removed", err)
	}
	if _, unconfirmed := removalReplies(t, "box"); !containsAny(out, unconfirmed) {
		t.Fatalf("the second alpha remove box answered %q, want the warning that the provider did not confirm the revocation", out)
	}
}
