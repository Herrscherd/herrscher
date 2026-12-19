package host

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/outbox"
)

func quietNoon() time.Time {
	return time.Date(2026, 12, 19, 12, 0, 0, 0, time.Local)
}

func storeWithWindow(t *testing.T, window state.QuietHours) *state.State {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if _, err := st.ChangeNotifications(func(current state.Notifications) (state.Notifications, error) {
		current.Quiet = window
		return current, nil
	}); err != nil {
		t.Fatalf("ChangeNotifications: %v", err)
	}
	return st
}

func windowAroundNoon() state.QuietHours {
	return state.QuietHours{From: state.ClockTime(11 * 60), To: state.ClockTime(13 * 60), Set: true}
}

func windowAfterNoon() state.QuietHours {
	return state.QuietHours{From: state.ClockTime(13 * 60), To: state.ClockTime(14 * 60), Set: true}
}

func accountNotice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeAccountFallback, Args: []contracts.Arg{contracts.Text("From", "work"), contracts.Text("To", "perso")}}
}

func TestQuietWindowHoldsAccountNoticesOffTheGatewayButKeepsThemOnTheSocket(t *testing.T) {
	recorder := &socketRecorder{}
	gateway := newNoticeGateway()
	gate := noticeGate{store: storeWithWindow(t, windowAroundNoon()), now: quietNoon}
	notices := newGatewayNotices([]Deps{{Gateway: gateway, Admin: labeledAdmin{"chat"}}}, recorder.sink()).withQuiet(gate)

	notices.Notify(t.Context(), testSession, state.HomeRef{ID: "home", Type: "forum"}, nil, "chan-1", i18n.English, accountNotice())
	notices.Wait()

	assertNoticeOnSocket(t, recorder, contracts.CodeAccountFallback)
	select {
	case record := <-gateway.delivered:
		t.Fatalf("the gateway received %+v during the quiet window", record)
	default:
	}
}

func TestOutsideTheQuietWindowAccountNoticesReachTheGateway(t *testing.T) {
	gateway := newNoticeGateway()
	gate := noticeGate{store: storeWithWindow(t, windowAfterNoon()), now: quietNoon}
	notices := newGatewayNotices([]Deps{{Gateway: gateway, Admin: labeledAdmin{"chat"}}}, nil).withQuiet(gate)

	notices.Notify(t.Context(), "", state.HomeRef{ID: "home", Type: "forum"}, nil, "chan-1", i18n.English, accountNotice())

	if record := awaitNotice(t, gateway); record.notice.Code != contracts.CodeAccountFallback {
		t.Fatalf("delivered %+v, want the account fallback notice", record)
	}
}

func TestQuietGateLetsTheSignInNoticesThrough(t *testing.T) {
	gate := noticeGate{store: storeWithWindow(t, windowAroundNoon()), now: quietNoon}
	for _, code := range []contracts.Code{contracts.CodeMCPSignInRequired, contracts.CodeConnectorSignIn, contracts.CodeConnectorSignInOAuth, contracts.CodeConnectorSignInLinkStays, contracts.CodeConnectorReconnect} {
		if gate.holds(contracts.Notice{Code: code}, false) {
			t.Fatalf("code %v is held in the quiet window, but the operator must act on it now", code)
		}
	}
	if !gate.holds(accountNotice(), false) {
		t.Fatal("an account notice is not held in the quiet window")
	}
}

func TestAnAgreementIsNotHeldByTheQuietWindow(t *testing.T) {
	gate := noticeGate{store: storeWithWindow(t, windowAroundNoon()), now: quietNoon}
	if gate.holds(accountNotice(), true) {
		t.Fatal("an agreement is held in the quiet window, but an agreement is never held")
	}
}

func quietDriver(t *testing.T, window state.QuietHours, gateway contracts.Gateway) (*sessionTable, *sessionDriver) {
	t.Helper()
	table := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	table.quiet = noticeGate{store: storeWithWindow(t, window), now: quietNoon}
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
	table.register("s1", driver)
	return table, driver
}

func TestQuietWindowHoldsSessionNoticesOnTheGateway(t *testing.T) {
	table, driver := quietDriver(t, windowAroundNoon(), newNoticeGateway())

	table.Notify("s1", accountNotice())
	if held := len(driver.notices); held != 0 {
		t.Fatalf("%d notices queued for the gateway during the quiet window, want none", held)
	}
}

func TestQuietWindowLetsSessionNoticesThroughOutsideIt(t *testing.T) {
	table, driver := quietDriver(t, windowAfterNoon(), newNoticeGateway())

	table.Notify("s1", accountNotice())
	if queued := len(driver.notices); queued != 1 {
		t.Fatalf("%d notices queued outside the quiet window, want one", queued)
	}
}

func TestQuietWindowHoldsBackendNoticesOnTheGateway(t *testing.T) {
	_, driver := quietDriver(t, windowAroundNoon(), newNoticeGateway())

	driver.notifyBackendNotice(contracts.Event{T: eventwire.EventBackendNotice, Value: "12"})
	if held := len(driver.notices); held != 0 {
		t.Fatalf("%d backend notices queued during the quiet window, want none", held)
	}
}

func TestQuietWindowHoldsCompactionNoticesOnTheGateway(t *testing.T) {
	gateway := newNoticeGateway()
	_, driver := quietDriver(t, windowAroundNoon(), gateway)
	set := driver.queueNotice(0, contracts.GatewaySet{Gateway: gateway}, accountNotice(), nil)
	if set != noticeHeld {
		t.Fatalf("a compaction notice during the quiet window is %v, want held", set)
	}
	if held := len(driver.notices); held != 0 {
		t.Fatalf("%d compaction notices queued during the quiet window, want none", held)
	}
}

func TestQuietWindowHoldsRelayedNoticesOnTheGateway(t *testing.T) {
	_, driver := quietDriver(t, windowAroundNoon(), newNoticeGateway())
	notice := accountNotice()

	driver.relayToGateways(contracts.Event{T: eventwire.EventProject, Notice: &notice})
	if held := len(driver.relays); held != 0 {
		t.Fatalf("%d relayed events carrying a notice during the quiet window, want none", held)
	}
}

type emittingNoticeGateway struct {
	*noticeGateway

	events []contracts.Event
}

func (g *emittingNoticeGateway) Emit(event contracts.Event) {
	g.events = append(g.events, event)
}

func TestAFailedCompactionDuringTheQuietWindowSendsNoNoticeToTheGateway(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAroundNoon(), gateway)
	driver.emitTap = func(contracts.Event) {}
	quiet := driver.quietFailure(contracts.TriggerManual)

	driver.failCompaction(t.Context(), contracts.TriggerManual, queueFullCompaction("s1"))

	failures := 0
	for _, event := range gateway.events {
		if event.T != eventwire.EventCompactionFailed {
			continue
		}
		failures++
		if event.Value != quiet.Value {
			t.Fatalf("a compaction failure carries more than the bare failure to the gateway during the quiet window: %q", event.Value)
		}
	}
	if failures != 1 {
		t.Fatalf("%d compaction failures sent to the gateway, want one bare failure", failures)
	}
	if held := len(driver.notices); held != 0 {
		t.Fatalf("%d notices queued during the quiet window, want none", held)
	}
}

func TestQuietWindowHoldsANoticeQueuedBeforeTheWindow(t *testing.T) {
	gateway := newNoticeGateway()
	_, driver := quietDriver(t, windowAroundNoon(), gateway)
	driver.deliverNotice(t.Context(), noticeDelivery{sink: gateway, conv: contracts.Conversation{Gateway: "chat", ID: "chan-1"}, lang: func() i18n.Language { return i18n.English }, notice: accountNotice()})
	if len(gateway.delivered) != 0 {
		t.Fatalf("a notice queued before the window was delivered during it: %d delivered", len(gateway.delivered))
	}
}

func TestQuietWindowHoldsARelayedNoticeQueuedBeforeTheWindow(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAroundNoon(), gateway)
	notice := accountNotice()
	driver.relayEvent(t.Context(), relayedEvent{index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, event: contracts.Event{T: eventwire.EventProject, Notice: &notice}, bypassElsewhere: true})
	if len(gateway.events) != 0 {
		t.Fatalf("a relayed notice queued before the window was emitted during it: %v", gateway.events)
	}
}

type recordingOperatorGateway struct {
	fakeGateway

	kind  string
	mu    sync.Mutex
	posts []contracts.Notice
}

func (g *recordingOperatorGateway) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: g.kind}
}

func (g *recordingOperatorGateway) PostNoticeForOperator(_ context.Context, _ contracts.Conversation, _ i18n.Language, notice contracts.Notice) (contracts.MessageID, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.posts = append(g.posts, notice)
	return contracts.MessageID("private-" + strconv.Itoa(len(g.posts))), nil
}

func (g *recordingOperatorGateway) WithdrawForOperator(context.Context, contracts.Conversation, contracts.MessageID) error {
	return nil
}

func (g *recordingOperatorGateway) privatePosts() []contracts.Notice {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.posts)
}

func operatorTableIn(t *testing.T, window state.QuietHours, gateway contracts.Gateway) *sessionTable {
	t.Helper()
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "alpha", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
	driver.quiet = noticeGate{store: storeWithWindow(t, window), now: quietNoon}
	return &sessionTable{m: map[string]*sessionDriver{"alpha": driver}}
}

func TestQuietWindowKeepsConnectorNoticesFromReachingTheOperator(t *testing.T) {
	gateway := &recordingOperatorGateway{kind: "chat"}
	table := operatorTableIn(t, windowAroundNoon(), gateway)

	if _, _, err := table.postToOperator(t.Context(), "alpha", contracts.Notice{Code: contracts.CodeConnectorNotice}, abandonedWait{}, newOperatorPostLedger(t.TempDir())); err != nil {
		t.Fatalf("the held connector notice reports %v, want no error", err)
	}

	if private := gateway.privatePosts(); len(private) != 0 {
		t.Fatalf("the operator received %d connector notices during the quiet window: %v", len(private), private)
	}
}

func TestOutsideTheQuietWindowConnectorNoticesReachTheOperator(t *testing.T) {
	gateway := &recordingOperatorGateway{kind: "chat"}
	table := operatorTableIn(t, windowAfterNoon(), gateway)

	_, landed, err := table.postToOperator(t.Context(), "alpha", contracts.Notice{Code: contracts.CodeConnectorNotice}, abandonedWait{}, newOperatorPostLedger(t.TempDir()))
	if err != nil || !landed {
		t.Fatalf("the connector notice landed %v with %v outside the quiet window, want it posted", landed, err)
	}
	if private := gateway.privatePosts(); len(private) != 1 {
		t.Fatalf("the operator received %d connector notices outside the quiet window, want 1", len(private))
	}
}

func abandonedRecord(code contracts.Code) operatorPostRecord {
	return operatorPostRecord{Gateway: "chat", Conversation: "chan-1", Abandon: abandonedWait{ID: "wait-1", Lang: i18n.English, Code: code}}
}

func TestQuietWindowHoldsTheAbandonedTurnRepostAfterARestart(t *testing.T) {
	gateway := &recordingOperatorGateway{kind: "chat"}
	quiet := noticeGate{store: storeWithWindow(t, windowAroundNoon()), now: quietNoon}

	abandonLeftPost(t.Context(), []Deps{{Gateway: gateway}}, abandonedRecord(contracts.CodeTurnInterrupted), quiet)

	if private := gateway.privatePosts(); len(private) != 0 {
		t.Fatalf("the abandoned turn was re-posted %d times during the quiet window", len(private))
	}
}

func TestQuietWindowStillLetsTheAbandonedSignInRepostThrough(t *testing.T) {
	gateway := &recordingOperatorGateway{kind: "chat"}
	quiet := noticeGate{store: storeWithWindow(t, windowAroundNoon()), now: quietNoon}

	abandonLeftPost(t.Context(), []Deps{{Gateway: gateway}}, abandonedRecord(contracts.CodeMCPSignInRequired), quiet)

	if private := gateway.privatePosts(); len(private) != 1 {
		t.Fatalf("the abandoned sign-in was re-posted %d times during the quiet window, want 1", len(private))
	}
}

func TestQuietWindowHoldsRecordedTurnPostsToTheGateway(t *testing.T) {
	gateway := newNoticeGateway()
	_, driver := quietDriver(t, windowAroundNoon(), gateway)

	posts := driver.postRecordedToGateways(t.Context(), driver.gateways, contracts.Notice{Code: contracts.CodeTurnInterrupted}, abandonedWait{ID: "wait-1", Code: contracts.CodeTurnInterrupted})

	if len(posts) != 0 || len(gateway.delivered) != 0 {
		t.Fatalf("a turn notice was recorded to the gateway during the quiet window: posts %v, delivered %d", posts, len(gateway.delivered))
	}
}

func TestQuietWindowHoldsTheUnsentFilesStatusOfAReply(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAroundNoon(), gateway)

	driver.noticeUnsentFiles(t.Context(), 0, contracts.GatewaySet{Gateway: gateway}, []contracts.OutboundFile{{Name: "notes.md"}})

	if len(gateway.events) != 0 {
		t.Fatalf("an unsent-files status reached the gateway during the quiet window: %v", gateway.events)
	}
}

func TestOutsideTheQuietWindowTheUnsentFilesStatusReachesTheGateway(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAfterNoon(), gateway)

	driver.noticeUnsentFiles(t.Context(), 0, contracts.GatewaySet{Gateway: gateway}, []contracts.OutboundFile{{Name: "notes.md"}})

	if len(gateway.events) != 1 || gateway.events[0].T != eventwire.EventStatus {
		t.Fatalf("outside the quiet window the gateway received %v, want one status", gateway.events)
	}
}

func TestQuietWindowHoldsTheRefusedAttachmentTextButNotTheReply(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAroundNoon(), gateway)
	driver.emitTap = func(contracts.Event) {}
	reply := contracts.Event{T: eventwire.EventReply, Done: true, Text: "voici la réponse"}

	driver.fanOutReply(t.Context(), reply, outbox.Frame{Refused: []string{"secret.bin"}})

	replies := 0
	for _, event := range gateway.events {
		if strings.Contains(event.Text, "secret.bin") {
			t.Fatalf("the refused attachment's text reached the gateway during the quiet window: %q", event.Text)
		}
		if event.T == eventwire.EventReply && event.Text == reply.Text {
			replies++
		}
	}
	if replies != 1 {
		t.Fatalf("the reply reached the gateway %d times with its own text, want once", replies)
	}
}

func TestOutsideTheQuietWindowTheRefusedAttachmentTextReachesTheGateway(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAfterNoon(), gateway)
	driver.emitTap = func(contracts.Event) {}

	driver.fanOutReply(t.Context(), contracts.Event{T: eventwire.EventReply, Done: true, Text: "voici la réponse"}, outbox.Frame{Refused: []string{"secret.bin"}})

	for _, event := range gateway.events {
		if strings.Contains(event.Text, "secret.bin") {
			return
		}
	}
	t.Fatalf("outside the quiet window the refused attachment's text never reached the gateway: %v", gateway.events)
}

func TestQuietWindowHoldsANoticeFannedOutToTheGateway(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAroundNoon(), gateway)
	driver.emitTap = func(contracts.Event) {}

	driver.fanOutNotice(t.Context(), accountNotice())

	for _, event := range gateway.events {
		if event.Notice != nil {
			t.Fatalf("a fanned-out notice reached the gateway during the quiet window: %+v", event.Notice)
		}
	}
}

func TestQuietWindowHoldsAFallbackRelayCarryingANotice(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAroundNoon(), gateway)
	notice := accountNotice()

	driver.relayEvent(t.Context(), relayedEvent{index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, event: contracts.Event{T: eventwire.EventCompactionFailed, Value: "fallback"}, bypassElsewhere: true, notice: &notice})

	if len(gateway.events) != 0 {
		t.Fatalf("a fallback relay carrying a notice was emitted during the quiet window: %v", gateway.events)
	}
}

func TestAHeldConnectorNoticeIsLoggedAsDebugNotAsAWarning(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}))

	reportUnheardConnectorNotice(log, true, "fam", "inst", "key")

	if !strings.Contains(out.String(), "level=DEBUG") || !strings.Contains(out.String(), "held by the quiet window") || strings.Contains(out.String(), "level=WARN") {
		t.Fatalf("a connector notice held by the quiet window logged %q, want one debug line", out.String())
	}
}

func TestAConnectorNoticeNotHeardOutsideTheWindowIsAWarning(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}))

	reportUnheardConnectorNotice(log, false, "fam", "inst", "key")

	if !strings.Contains(out.String(), "level=WARN") {
		t.Fatalf("a connector notice not heard outside the window logged %q, want a warning", out.String())
	}
}
