package host

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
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

func noticeState(t *testing.T) *state.State {
	t.Helper()
	return state.NewStateWith(filepath.Join(t.TempDir(), "state.json"), func(name string, data []byte, perm os.FileMode) error {
		return os.WriteFile(name, data, perm)
	})
}

func accountNotice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeAccountFallback, Args: []contracts.Arg{contracts.Text("From", "work"), contracts.Text("To", "perso")}}
}

func TestQuietWindowHoldsAccountNoticesOffTheGatewayButKeepsThemOnTheSocket(t *testing.T) {
	recorder := &socketRecorder{}
	chatGateway := newNoticeGateway()
	sessions := newSessionTable(tableNeeds{messages: clitext.NewMessages(), store: noticeState(t), gateways: []Deps{{Gateway: chatGateway, Admin: labeledAdmin{"chat"}}}, quiet: quietAtNoon(t, windowAroundNoon())})
	sessions.notices = recorder.sink()
	notices := newHomeNotices(sessions)

	notices.Notify(t.Context(), testSession, home.Ref{ID: "home", Type: "forum"}, nil, "chan-1", i18n.English, accountNotice())
	notices.Wait()

	assertNoticeOnSocket(t, recorder, contracts.CodeAccountFallback)
	select {
	case record := <-chatGateway.delivered:
		t.Fatalf("the gateway received %+v during the quiet window", record)
	default:
	}
}

func TestOutsideTheQuietWindowAccountNoticesReachTheGateway(t *testing.T) {
	chatGateway := newNoticeGateway()
	sessions := newSessionTable(tableNeeds{messages: clitext.NewMessages(), store: noticeState(t), gateways: []Deps{{Gateway: chatGateway, Admin: labeledAdmin{"chat"}}}, quiet: quietAtNoon(t, windowAfterNoon())})
	notices := newHomeNotices(sessions)

	notices.Notify(t.Context(), "", home.Ref{ID: "home", Type: "forum"}, nil, "chan-1", i18n.English, accountNotice())

	if record := awaitNotice(t, chatGateway); record.notice.Code != contracts.CodeAccountFallback {
		t.Fatalf("delivered %+v, want the account fallback notice", record)
	}
}

func quietDriver(t *testing.T, window approval.QuietHours, chatGateway gateway.Gateway) (*sessionTable, *live.Session) {
	t.Helper()
	table := idleTable()
	driver := testDriver(driverNeeds{name: "s1", following: followedBy(plugin.GatewaySet{Gateway: chatGateway}), quiet: quietAtNoon(t, window)})
	table.register(driver)
	return table, driver
}

func requireHeldBack(t *testing.T, driver *live.Session, chatGateway *noticeGateway) {
	t.Helper()
	driver.Delivery.Start(t.Context())
	driver.Delivery.TellAgreement(t.Context(), contracts.Notice{Code: contracts.CodeApprovalReminder})
	if first := awaitNotice(t, chatGateway); first.notice.Code != contracts.CodeApprovalReminder {
		t.Fatalf("the gateway got %+v during the quiet window, want only the notice of an agreement", first.notice)
	}
}

func TestQuietWindowHoldsSessionNoticesOnTheGateway(t *testing.T) {
	chatGateway := newNoticeGateway()
	table, driver := quietDriver(t, windowAroundNoon(), chatGateway)

	table.Notify(t.Context(), "s1", accountNotice())
	requireHeldBack(t, driver, chatGateway)
}

func TestQuietWindowLetsSessionNoticesThroughOutsideIt(t *testing.T) {
	chatGateway := newNoticeGateway()
	table, driver := quietDriver(t, windowAfterNoon(), chatGateway)

	table.Notify(t.Context(), "s1", accountNotice())
	driver.Delivery.Start(t.Context())
	if got := awaitNotice(t, chatGateway); got.notice.Code != contracts.CodeAccountFallback {
		t.Fatalf("outside the quiet window the gateway got %+v, want the account notice", got.notice)
	}
}

func TestQuietWindowHoldsBackendNoticesOnTheGateway(t *testing.T) {
	chatGateway := newNoticeGateway()
	_, driver := quietDriver(t, windowAroundNoon(), chatGateway)

	driver.Voice.NotifyFromAgent(t.Context(), contracts.Event{Body: contracts.BackendNoticeEvent{Code: 12}})
	requireHeldBack(t, driver, chatGateway)
}

type emittingNoticeGateway struct {
	*noticeGateway

	events []contracts.Event
}

func (g *emittingNoticeGateway) Emit(event contracts.Event) {
	g.events = append(g.events, event)
}
