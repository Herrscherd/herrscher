package host

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/live"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
	"github.com/Herrscherd/herrscher/core/internal/state"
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

	notices.Notify(t.Context(), testSession, home.Ref{ID: "home", Type: "forum"}, nil, "chan-1", i18n.English, accountNotice())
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

	notices.Notify(t.Context(), "", home.Ref{ID: "home", Type: "forum"}, nil, "chan-1", i18n.English, accountNotice())

	if record := awaitNotice(t, gateway); record.notice.Code != contracts.CodeAccountFallback {
		t.Fatalf("delivered %+v, want the account fallback notice", record)
	}
}

func quietDriver(t *testing.T, window approval.QuietHours, gateway contracts.Gateway) (*sessionTable, *live.Session) {
	t.Helper()
	table := newSessionTable(clitext.NewMessages(), nil, nil)
	driver := testDriver(driverNeeds{name: "s1", following: followedBy(contracts.GatewaySet{Gateway: gateway}), quiet: quietAtNoon(t, window)})
	table.register(driver)
	return table, driver
}

func requireHeldBack(t *testing.T, driver *live.Session, gateway *noticeGateway) {
	t.Helper()
	driver.Delivery.Start(t.Context())
	driver.Delivery.TellAgreement(t.Context(), contracts.Notice{Code: contracts.CodeApprovalReminder})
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
	driver.Delivery.Start(t.Context())
	if got := awaitNotice(t, gateway); got.notice.Code != contracts.CodeAccountFallback {
		t.Fatalf("outside the quiet window the gateway got %+v, want the account notice", got.notice)
	}
}

func TestQuietWindowHoldsBackendNoticesOnTheGateway(t *testing.T) {
	gateway := newNoticeGateway()
	_, driver := quietDriver(t, windowAroundNoon(), gateway)

	driver.Voice.NotifyFromAgent(t.Context(), contracts.Event{T: eventwire.EventBackendNotice, Value: "12"})
	requireHeldBack(t, driver, gateway)
}

type emittingNoticeGateway struct {
	*noticeGateway

	events []contracts.Event
}

func (g *emittingNoticeGateway) Emit(event contracts.Event) {
	g.events = append(g.events, event)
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
