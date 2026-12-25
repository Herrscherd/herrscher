package host

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcmd"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	signInTestServer = "family-b"
	signInTestPerson = "alex"
	signInTestURL    = "https://agenda.example/mcp"
	signInTestWait   = 50 * time.Millisecond
	signInHoldWait   = 2 * time.Second
	signInWatchdog   = 5 * time.Second
)

type recordedSignInNotice struct {
	lang      i18n.Language
	posted    []string
	told      []string
	withdrawn int
	announced chan string
}

func (n *recordedSignInNotice) render(notice contracts.Notice) string {
	lang := n.lang
	if lang == 0 {
		lang = i18n.English
	}
	text, err := contracts.NewRenderer().Render(lang, notice)
	if err != nil {
		return err.Error()
	}
	return text
}

func (n *recordedSignInNotice) post(_ context.Context, _ string, notice contracts.Notice, _ operatorpost.Wait) func(context.Context) bool {
	text := n.render(notice)
	n.posted = append(n.posted, text)
	select {
	case n.announced <- text:
	default:
	}
	return func(context.Context) bool {
		n.withdrawn++
		return true
	}
}

func (n *recordedSignInNotice) tell(_ context.Context, _ string, notice contracts.Notice, _ operatorpost.Wait) func(context.Context) {
	text := n.render(notice)
	n.told = append(n.told, text)
	return func(context.Context) {}
}

type signInFixture struct {
	store  *state.State
	waits  *signInWaits
	notice *recordedSignInNotice
	driver *sessionDriver
	bus    *[]contracts.Event
}

func newSignInFixture(t *testing.T, owner, person string, wait time.Duration) signInFixture {
	t.Helper()
	store := state.NewState(t.TempDir() + "/state.json")
	if err := store.AddMCPServers([]mcp.Record{{Name: signInTestServer, Transport: "http", URL: signInTestURL, Status: mcp.StatusPending, Owner: owner, Cause: mcpregistry.CauseOAuthExpired, OAuth: &mcp.OAuth{ClientID: "client"}}}); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	if err := store.SetMCPDefaultUse(signInTestServer, true); err != nil {
		t.Fatalf("SetMCPDefaultUse: %v", err)
	}
	if err := store.AddSessionInSlot(state.Session{Name: "alpha", Person: person}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	notice := &recordedSignInNotice{announced: make(chan string, 8)}
	driver := newSessionDriver(clitext.NewMessages(), "alpha", []contracts.GatewaySet{}, nil, nil, io.Discard)
	driver.signIns = newSignInWaits()
	driver.signInStore = store
	driver.signInKeeper = testKeeper(t)
	driver.notice = notice
	driver.signInWait = wait
	bus := &[]contracts.Event{}
	driver.emitTap = func(event contracts.Event) { *bus = append(*bus, event) }
	return signInFixture{store: store, waits: driver.signIns, notice: notice, driver: driver, bus: bus}
}

func noticeEvents(bus *[]contracts.Event, code contracts.Code) []contracts.Event {
	var matched []contracts.Event
	for idx := range *bus {
		if event := &(*bus)[idx]; event.Notice != nil && event.Notice.Code == code {
			matched = append(matched, *event)
		}
	}
	return matched
}

func sameRendering(got, want contracts.Notice) bool {
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		rendered := clitext.RenderNotice(lang, want)
		if rendered == "" || clitext.RenderNotice(lang, got) != rendered {
			return false
		}
	}
	return got.Code == want.Code
}

func runAwaitSignIns(ctx context.Context, driver *sessionDriver) <-chan signInOutcome {
	done := make(chan signInOutcome, 1)
	go func() { done <- driver.awaitSignIns(ctx) }()
	return done
}

func awaitOutcome(t *testing.T, done <-chan signInOutcome) signInOutcome {
	t.Helper()
	select {
	case outcome := <-done:
		return outcome
	case <-time.After(signInWatchdog):
		t.Fatal("the turn was still waiting after the watchdog")
		return signInReady
	}
}

func awaitAnnouncement(t *testing.T, notice *recordedSignInNotice) {
	t.Helper()
	select {
	case <-notice.announced:
	case <-time.After(signInWatchdog):
		t.Fatal("the sign in was never announced")
	}
}

func TestSignInEventNamesTheServerAndCarriesNoSecret(t *testing.T) {
	fixture := newSignInFixture(t, signInTestPerson, signInTestPerson, signInTestWait)

	if outcome := fixture.driver.awaitSignIns(context.Background()); outcome == signInReady {
		t.Fatal("the turn resumed although the server is still to sign in")
	}
	if len(fixture.notice.posted) != 1 {
		t.Fatalf("posted %d notices, want 1", len(fixture.notice.posted))
	}
	text := fixture.notice.posted[0]
	if !strings.Contains(text, signInTestServer) || !strings.Contains(text, strings.Join(mcpcmd.ConnectArgs(signInTestServer), signInCommandSeparator)) {
		t.Fatalf("notice %q does not name the server and the command", text)
	}
	for _, secret := range []string{signInTestURL, "https://", "Bearer", "token"} {
		if strings.Contains(text, secret) {
			t.Fatalf("notice %q leaks %q", text, secret)
		}
	}
	if len(fixture.notice.told) < 1 || fixture.notice.told[0] != text {
		t.Fatalf("gateways were told %q, want the same notice first", fixture.notice.told)
	}
	required := noticeEvents(fixture.bus, contracts.CodeMCPSignInRequired)
	if len(required) != 1 {
		t.Fatalf("the bus carries %d sign in notices, want 1", len(required))
	}
	want := contracts.Notice{Code: contracts.CodeMCPSignInRequired, Args: []contracts.Arg{
		contracts.Text(clitext.ParamName, signInTestServer),
		contracts.Text(clitext.ParamCommand, strings.Join(mcpcmd.ConnectArgs(signInTestServer), signInCommandSeparator)),
	}}
	if !sameRendering(*required[0].Notice, want) {
		t.Fatalf("bus notice = %+v, want the code and its parameters %+v", *required[0].Notice, want)
	}
	if required[0].T != eventwire.EventStatus || required[0].Text != "" {
		t.Fatalf("bus event = %+v, want a status event that carries the code and no text", required[0])
	}
}

func TestSignInNoticeFollowsTheConversationLanguage(t *testing.T) {
	fixture := newSignInFixture(t, signInTestPerson, signInTestPerson, signInTestWait)
	fixture.driver.language = func() i18n.Language { return i18n.French }
	fixture.notice.lang = i18n.French

	fixture.driver.awaitSignIns(context.Background())
	if len(fixture.notice.posted) != 1 {
		t.Fatalf("posted %d notices, want 1", len(fixture.notice.posted))
	}
	if want := "le serveur MCP « " + signInTestServer + " » doit être reconnecté"; !strings.Contains(fixture.notice.posted[0], want) {
		t.Fatalf("operator notice %q, want the French wording %q", fixture.notice.posted[0], want)
	}
}

func TestSignInExpiryNamesEveryServerStillWaiting(t *testing.T) {
	fixture := newSignInFixture(t, signInTestPerson, signInTestPerson, signInTestWait)
	const second = "calendrier"
	if err := fixture.driver.signInStore.AddMCPServers([]mcp.Record{{Name: second, Transport: "http", URL: "https://cal.example/mcp", Status: mcp.StatusPending, Owner: signInTestPerson, Cause: mcpregistry.CauseOAuthExpired, OAuth: &mcp.OAuth{ClientID: "client"}}}); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	if err := fixture.driver.signInStore.SetMCPDefaultUse(second, true); err != nil {
		t.Fatalf("SetMCPDefaultUse: %v", err)
	}

	if outcome := fixture.driver.awaitSignIns(context.Background()); outcome != signInExpired {
		t.Fatalf("outcome = %v, want the wait to expire", outcome)
	}
	expired := fixture.notice.told[len(fixture.notice.told)-1]
	if !strings.Contains(expired, signInTestServer) || !strings.Contains(expired, second) {
		t.Fatalf("expiry notice %q does not name both waiting servers", expired)
	}
	events := noticeEvents(fixture.bus, contracts.CodeMCPSignInExpired)
	if len(events) != 1 || events[0].Text != "" {
		t.Fatalf("expiry events = %+v, want one status event that carries the code and no text", events)
	}
	if rendered := clitext.RenderNotice(i18n.English, *events[0].Notice); rendered != expired {
		t.Fatalf("expiry notice renders %q on the bus, gateways were told %q", rendered, expired)
	}
	if !strings.Contains(clitext.RenderNotice(i18n.English, *events[0].Notice), second) {
		t.Fatalf("expiry notice on the bus does not name %q", second)
	}
}

func TestSignInSuspendsTheTurnUntilTheServerIsSignedIn(t *testing.T) {
	fixture := newSignInFixture(t, signInTestPerson, signInTestPerson, signInHoldWait)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := runAwaitSignIns(ctx, fixture.driver)
	awaitAnnouncement(t, fixture.notice)
	select {
	case outcome := <-done:
		t.Fatalf("the turn returned %v before the server was signed in, want it suspended", outcome)
	case <-time.After(signInTestWait):
	}
	cancel()
	if outcome := awaitOutcome(t, done); outcome != signInStopped {
		t.Fatalf("outcome after cancellation = %v, want stopped", outcome)
	}
}

func TestSignInResumesTheTurnOnceTheServerIsConnected(t *testing.T) {
	fixture := newSignInFixture(t, signInTestPerson, signInTestPerson, signInHoldWait)

	done := runAwaitSignIns(context.Background(), fixture.driver)
	awaitAnnouncement(t, fixture.notice)
	if err := fixture.driver.signInKeeper.SaveTokens(context.Background(), signInTestServer, oauthflow.Tokens{AccessToken: "access", RefreshToken: "refresh", Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatalf("SaveTokens: %v", err)
	}
	if _, err := fixture.store.UpdateMCPServer(signInTestServer, func(server *mcp.Record) {
		server.Cause = ""
		server.Status = mcp.StatusConnected
		server.OAuth = &mcp.OAuth{ClientID: "client"}
	}); err != nil {
		t.Fatalf("UpdateMCPServer: %v", err)
	}
	fixture.waits.signalConnected(signInTestPerson)

	if outcome := awaitOutcome(t, done); outcome != signInReady {
		t.Fatalf("outcome after the server was connected = %v, want ready", outcome)
	}
	if fixture.notice.withdrawn != 1 {
		t.Fatalf("withdrew the notice %d times, want 1", fixture.notice.withdrawn)
	}
}

func TestSignInCancellationEndsTheTurnCleanly(t *testing.T) {
	fixture := newSignInFixture(t, signInTestPerson, signInTestPerson, signInHoldWait)
	ctx, cancel := context.WithCancel(context.Background())

	done := runAwaitSignIns(ctx, fixture.driver)
	awaitAnnouncement(t, fixture.notice)
	cancel()

	if outcome := awaitOutcome(t, done); outcome != signInStopped {
		t.Fatalf("outcome of a cancelled turn = %v, want stopped", outcome)
	}
	if fixture.notice.withdrawn != 1 {
		t.Fatalf("withdrew the notice %d times, want 1", fixture.notice.withdrawn)
	}
}

func TestUserInterruptEndsTheSuspendedTurn(t *testing.T) {
	fixture := newSignInFixture(t, signInTestPerson, signInTestPerson, signInHoldWait)

	done := runAwaitSignIns(context.Background(), fixture.driver)
	awaitAnnouncement(t, fixture.notice)
	fixture.driver.Interrupt()

	if outcome := awaitOutcome(t, done); outcome != signInInterrupted {
		t.Fatalf("outcome of an interrupted turn = %v, want interrupted", outcome)
	}
	if fixture.notice.withdrawn != 1 {
		t.Fatalf("withdrew the notice %d times, want 1", fixture.notice.withdrawn)
	}
}

func TestSignInBoundedDelayEndsTheTurnCleanly(t *testing.T) {
	fixture := newSignInFixture(t, signInTestPerson, signInTestPerson, signInTestWait)

	if outcome := awaitOutcome(t, runAwaitSignIns(context.Background(), fixture.driver)); outcome != signInExpired {
		t.Fatalf("outcome of a turn still waiting after its delay = %v, want expired", outcome)
	}
	if fixture.notice.withdrawn != 1 {
		t.Fatalf("withdrew the notice %d times, want 1", fixture.notice.withdrawn)
	}
	if last := fixture.notice.told[len(fixture.notice.told)-1]; !strings.Contains(last, signInTestServer) {
		t.Fatalf("expiry notice %q does not name the server", last)
	}
}

func TestSignInIgnoresAnotherPersonsServer(t *testing.T) {
	fixture := newSignInFixture(t, "sam", signInTestPerson, signInTestWait)

	if outcome := awaitOutcome(t, runAwaitSignIns(context.Background(), fixture.driver)); outcome != signInReady {
		t.Fatalf("outcome = %v, want the turn to run: the server belongs to another person", outcome)
	}
	if len(fixture.notice.posted) != 0 {
		t.Fatalf("posted %d notices for another person's server, want none", len(fixture.notice.posted))
	}
}

func setSignInServer(t *testing.T, fixture signInFixture, change func(*mcp.Record)) {
	t.Helper()
	if _, err := fixture.store.UpdateMCPServer(signInTestServer, change); err != nil {
		t.Fatalf("UpdateMCPServer: %v", err)
	}
}

func requireReadyWithoutNotice(t *testing.T, fixture signInFixture, why string) {
	t.Helper()
	if outcome := awaitOutcome(t, runAwaitSignIns(context.Background(), fixture.driver)); outcome != signInReady {
		t.Fatalf("outcome = %v, want the turn to run: %s", outcome, why)
	}
	if len(fixture.notice.posted) != 0 {
		t.Fatalf("posted %d notices, want none: %s", len(fixture.notice.posted), why)
	}
}

func TestAnUnconnectedRemoteServerWithoutOAuthDoesNotHoldTurns(t *testing.T) {
	fixture := newSignInFixture(t, "", authz.LocalPersonID, signInTestWait)
	setSignInServer(t, fixture, func(server *mcp.Record) {
		server.OAuth, server.Cause, server.Status = nil, "", mcp.StatusPending
	})

	requireReadyWithoutNotice(t, fixture, "a remote server without OAuth is left to mcp connect")
}

func TestAConnectedRemoteServerWithoutOAuthDoesNotHoldTurns(t *testing.T) {
	fixture := newSignInFixture(t, "", authz.LocalPersonID, signInTestWait)
	setSignInServer(t, fixture, func(server *mcp.Record) {
		server.OAuth, server.Cause, server.Status = nil, "", mcp.StatusConnected
	})

	requireReadyWithoutNotice(t, fixture, "a connected remote server is served")
}

func TestAnUnreachableRemoteServerWithoutOAuthDoesNotHoldTurns(t *testing.T) {
	fixture := newSignInFixture(t, "", authz.LocalPersonID, signInTestWait)
	setSignInServer(t, fixture, func(server *mcp.Record) {
		server.OAuth, server.Cause, server.Status = nil, "unreachable", mcp.StatusFailed
	})

	requireReadyWithoutNotice(t, fixture, "an unreachable server without OAuth is reported through its failed state")
}

func TestAnUnavailableOAuthProviderDoesNotHoldTurns(t *testing.T) {
	fixture := newSignInFixture(t, "", authz.LocalPersonID, signInTestWait)
	setSignInServer(t, fixture, func(server *mcp.Record) {
		server.Cause, server.Status = mcpregistry.CauseOAuthUnavailable, mcp.StatusFailed
	})

	requireReadyWithoutNotice(t, fixture, "a provider that does not answer is reported through its failed state")
}

func TestAnOAuthServerWithoutTokenHoldsTheFirstTurn(t *testing.T) {
	fixture := newSignInFixture(t, signInTestPerson, signInTestPerson, signInTestWait)
	setSignInServer(t, fixture, func(server *mcp.Record) {
		server.Cause, server.Status = "", mcp.StatusPending
	})
	var emitted []contracts.Event
	fixture.driver.emitTap = func(event contracts.Event) { emitted = append(emitted, event) }

	_, _, ok := fixture.driver.prepareTurn(context.Background(), queued{ev: contracts.Event{T: eventwire.EventInput, Who: "operator", Text: "hello"}})
	if ok {
		t.Fatal("the first turn ran although its OAuth server has no token")
	}
	if len(fixture.notice.posted) != 1 {
		t.Fatalf("posted %d sign in notices on the first turn, want 1", len(fixture.notice.posted))
	}
	if !hasAbandonedEvent(emitted, "hello") {
		t.Fatalf("the first message was not reported abandoned: %+v", emitted)
	}
}

func TestTurnPreparationWaitsForASignInBeforeItStarts(t *testing.T) {
	fixture := newSignInFixture(t, signInTestPerson, signInTestPerson, signInTestWait)
	var emitted []contracts.Event
	fixture.driver.emitTap = func(event contracts.Event) { emitted = append(emitted, event) }

	_, _, ok := fixture.driver.prepareTurn(context.Background(), queued{ev: contracts.Event{T: eventwire.EventInput, Who: "operator", Text: "hello"}})
	if ok {
		t.Fatal("a turn was prepared while its MCP server was still to sign in")
	}
	if turnID, opened := fixture.driver.mark.Current(); opened {
		t.Fatalf("a turn %q was opened behind the sign in", turnID)
	}
	if !hasAbandonedEvent(emitted, "hello") {
		t.Fatalf("the queued message was not reported abandoned: %+v", emitted)
	}
}

func TestShutdownAbandonsTheSuspendedMessageExplicitly(t *testing.T) {
	fixture := newSignInFixture(t, signInTestPerson, signInTestPerson, signInHoldWait)
	var emitted []contracts.Event
	fixture.driver.emitTap = func(event contracts.Event) { emitted = append(emitted, event) }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, _, ok := fixture.driver.prepareTurn(ctx, queued{ev: contracts.Event{T: eventwire.EventInput, Who: "operator", Text: "hello"}}); ok {
		t.Fatal("a turn was prepared after the daemon stopped")
	}
	if !hasAbandonedEvent(emitted, "hello") {
		t.Fatalf("the message was not reported abandoned on shutdown: %+v", emitted)
	}
	if fixture.notice.withdrawn != 1 {
		t.Fatalf("withdrew the notice %d times, want 1", fixture.notice.withdrawn)
	}
}

func hasAbandonedEvent(events []contracts.Event, text string) bool {
	for idx := range events {
		if events[idx].T == eventwire.EventAbandoned && events[idx].Text == text {
			return true
		}
	}
	return false
}
