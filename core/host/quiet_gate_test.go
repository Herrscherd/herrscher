package host

import (
	"bytes"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/outbox"
)

func quietNoon() time.Time {
	return time.Date(2026, 12, 19, 12, 0, 0, 0, time.Local)
}

func storeWithWindow(t *testing.T, window approval.QuietHours) *state.State {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if _, err := st.ChangeNotifications(func(current approval.Notifications) (approval.Notifications, error) {
		current.Quiet = window
		return current, nil
	}); err != nil {
		t.Fatalf("ChangeNotifications: %v", err)
	}
	return st
}

func windowAroundNoon() approval.QuietHours {
	return approval.QuietHours{From: approval.ClockTime(11 * 60), To: approval.ClockTime(13 * 60), Set: true}
}

func windowAfterNoon() approval.QuietHours {
	return approval.QuietHours{From: approval.ClockTime(13 * 60), To: approval.ClockTime(14 * 60), Set: true}
}

func quietAtNoon(t *testing.T, window approval.QuietHours) quiet.Gate {
	t.Helper()
	return quietGateOf(storeWithWindow(t, window), quietNoon, runAfter)
}

func accountNotice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeAccountFallback, Args: []contracts.Arg{contracts.Text("From", "work"), contracts.Text("To", "perso")}}
}

func TestQuietWindowHoldsAccountNoticesOffTheGatewayButKeepsThemOnTheSocket(t *testing.T) {
	recorder := &socketRecorder{}
	gateway := newNoticeGateway()
	gate := quietAtNoon(t, windowAroundNoon())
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
	gate := quietAtNoon(t, windowAfterNoon())
	notices := newGatewayNotices([]Deps{{Gateway: gateway, Admin: labeledAdmin{"chat"}}}, nil).withQuiet(gate)

	notices.Notify(t.Context(), "", state.HomeRef{ID: "home", Type: "forum"}, nil, "chan-1", i18n.English, accountNotice())

	if record := awaitNotice(t, gateway); record.notice.Code != contracts.CodeAccountFallback {
		t.Fatalf("delivered %+v, want the account fallback notice", record)
	}
}

func quietDriver(t *testing.T, window approval.QuietHours, gateway contracts.Gateway) (*sessionTable, *sessionDriver) {
	t.Helper()
	table := newSessionTable(clitext.NewMessages(), nil, nil)
	driver := newSessionDriver(clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
	driver.deliverThrough(quietAtNoon(t, window))
	table.register("s1", driver)
	return table, driver
}

func requireHeldBack(t *testing.T, driver *sessionDriver, gateway *noticeGateway) {
	t.Helper()
	driver.delivery.Start(t.Context())
	driver.delivery.TellAgreement(t.Context(), contracts.Notice{Code: contracts.CodeApprovalReminder})
	if first := awaitNotice(t, gateway); first.notice.Code != contracts.CodeApprovalReminder {
		t.Fatalf("the gateway got %+v during the quiet window, want only the notice of an agreement", first.notice)
	}
}

func TestQuietWindowHoldsSessionNoticesOnTheGateway(t *testing.T) {
	gateway := newNoticeGateway()
	table, driver := quietDriver(t, windowAroundNoon(), gateway)

	table.Notify(t.Context(), "s1", accountNotice())
	requireHeldBack(t, driver, gateway)
}

func TestQuietWindowLetsSessionNoticesThroughOutsideIt(t *testing.T) {
	gateway := newNoticeGateway()
	table, driver := quietDriver(t, windowAfterNoon(), gateway)

	table.Notify(t.Context(), "s1", accountNotice())
	driver.delivery.Start(t.Context())
	if got := awaitNotice(t, gateway); got.notice.Code != contracts.CodeAccountFallback {
		t.Fatalf("outside the quiet window the gateway got %+v, want the account notice", got.notice)
	}
}

func TestQuietWindowHoldsBackendNoticesOnTheGateway(t *testing.T) {
	gateway := newNoticeGateway()
	_, driver := quietDriver(t, windowAroundNoon(), gateway)

	driver.notifyBackendNotice(t.Context(), contracts.Event{T: eventwire.EventBackendNotice, Value: "12"})
	requireHeldBack(t, driver, gateway)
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
	unheard := driver.quietFailure(contracts.TriggerManual)

	driver.failCompaction(t.Context(), contracts.TriggerManual, queueFullCompaction("s1"))

	failures := 0
	for _, event := range gateway.events {
		if event.T != eventwire.EventCompactionFailed {
			continue
		}
		failures++
		if event.Value != unheard.Value {
			t.Fatalf("a compaction failure carries more than the bare failure to the gateway during the unheard window: %q", event.Value)
		}
	}
	if failures != 1 {
		t.Fatalf("%d compaction failures sent to the gateway, want one bare failure", failures)
	}
	requireHeldBack(t, driver, gateway.noticeGateway)
}

func TestQuietWindowHoldsTheUnsentFilesStatusOfAReply(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAroundNoon(), gateway)

	driver.noticeUnsentFiles(t.Context(), roomAt(0, gateway), []contracts.OutboundFile{{Name: "notes.md"}})

	if len(gateway.events) != 0 {
		t.Fatalf("an unsent-files status reached the gateway during the quiet window: %v", gateway.events)
	}
}

func TestOutsideTheQuietWindowTheUnsentFilesStatusReachesTheGateway(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAfterNoon(), gateway)

	driver.noticeUnsentFiles(t.Context(), roomAt(0, gateway), []contracts.OutboundFile{{Name: "notes.md"}})

	if len(gateway.events) != 1 || gateway.events[0].T != eventwire.EventStatus {
		t.Fatalf("outside the quiet window the gateway received %v, want one status", gateway.events)
	}
}

func TestQuietWindowHoldsTheRefusedAttachmentTextButNotTheReply(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAroundNoon(), gateway)
	driver.emitTap = func(contracts.Event) {}
	reply := contracts.Event{T: eventwire.EventReply, Done: true, Text: "voici la réponse"}

	driver.fanOutReply(t.Context(), reply, outbox.Frame{Refused: []string{"secret.bin"}}, false)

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

	driver.fanOutReply(t.Context(), contracts.Event{T: eventwire.EventReply, Done: true, Text: "voici la réponse"}, outbox.Frame{Refused: []string{"secret.bin"}}, false)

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

func TestQuietWindowSendsOnlyTheBareCompactionFailureForABridgeGone(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAroundNoon(), gateway)
	driver.emitTap = func(contracts.Event) {}
	bare := driver.quietFailure(contracts.TriggerManual)

	driver.failCompaction(t.Context(), contracts.TriggerManual, bridgelink.ErrGone)

	if len(gateway.events) != 1 || gateway.events[0].Value != bare.Value {
		t.Fatalf("a bridge_gone failure during the quiet window sent %v, want only the bare failure", gateway.events)
	}
}

func TestOutsideTheQuietWindowABridgeGoneCarriesItsReason(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAfterNoon(), gateway)
	driver.emitTap = func(contracts.Event) {}
	bare := driver.quietFailure(contracts.TriggerManual)

	driver.failCompaction(t.Context(), contracts.TriggerManual, bridgelink.ErrGone)

	if len(gateway.events) != 1 || gateway.events[0].Value == bare.Value {
		t.Fatalf("outside the quiet window the bridge_gone failure sent %v, want the failure with its reason", gateway.events)
	}
}

func TestQuietWindowHoldsAHostStatusOfFanOut(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAroundNoon(), gateway)
	var tapped []contracts.Event
	driver.emitTap = func(event contracts.Event) { tapped = append(tapped, event) }

	driver.fanOutHost(t.Context(), contracts.Event{T: eventwire.EventStatus, Text: "budget atteint"})

	for _, event := range gateway.events {
		if strings.Contains(event.Text, "budget atteint") {
			t.Fatalf("a host status reached the gateway during the quiet window: %+v", event)
		}
	}
	if len(tapped) != 1 {
		t.Fatalf("the host status reached the events socket %d times, want once: the socket is never held", len(tapped))
	}
}

func TestOutsideTheQuietWindowAHostStatusReachesTheGateway(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAfterNoon(), gateway)
	driver.emitTap = func(contracts.Event) {}

	driver.fanOutHost(t.Context(), contracts.Event{T: eventwire.EventStatus, Text: "budget atteint"})

	for _, event := range gateway.events {
		if strings.Contains(event.Text, "budget atteint") {
			return
		}
	}
	t.Fatalf("outside the quiet window the host status never reached the gateway: %v", gateway.events)
}

func TestQuietWindowHoldsACompactionProgressDetail(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAroundNoon(), gateway)
	driver.emitTap = func(contracts.Event) {}

	driver.compactionProgress(t.Context())(contracts.BackendEvent{Detail: "compactage en cours"})

	for _, event := range gateway.events {
		if strings.Contains(event.Text, "compactage en cours") {
			t.Fatalf("a compaction progress detail reached the gateway during the quiet window: %+v", event)
		}
	}
}

func TestQuietWindowLetsTheAgentReplyAndASignInThrough(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAroundNoon(), gateway)
	driver.emitTap = func(contracts.Event) {}

	driver.fanOut(t.Context(), contracts.Event{T: eventwire.EventReply, Done: true, Text: "réponse de l'agent"})
	driver.fanOutNotice(t.Context(), contracts.Notice{Code: contracts.CodeMCPSignInRequired})

	var reply, signIn bool
	for _, event := range gateway.events {
		reply = reply || event.Text == "réponse de l'agent"
		signIn = signIn || (event.Notice != nil && event.Notice.Code == contracts.CodeMCPSignInRequired)
	}
	if !reply || !signIn {
		t.Fatalf("during the quiet window the reply passed %v and the sign-in passed %v, want both", reply, signIn)
	}
}

func TestQuietWindowHoldsThePluginNoteOfACompaction(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAroundNoon(), gateway)
	driver.emitTap = func(contracts.Event) {}

	driver.announceCompaction(t.Context(), contracts.TriggerManual, contracts.CompactResult{Note: "note du plugin"})

	for _, event := range gateway.events {
		if strings.Contains(event.Text, "note du plugin") {
			t.Fatalf("a plugin note reached the gateway during the quiet window: %+v", event)
		}
	}
}

func TestOutsideTheQuietWindowThePluginNoteReachesTheGateway(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAfterNoon(), gateway)
	driver.emitTap = func(contracts.Event) {}

	driver.announceCompaction(t.Context(), contracts.TriggerManual, contracts.CompactResult{Note: "note du plugin"})

	for _, event := range gateway.events {
		if strings.Contains(event.Text, "note du plugin") {
			return
		}
	}
	t.Fatalf("outside the quiet window the plugin note never reached the gateway: %v", gateway.events)
}
