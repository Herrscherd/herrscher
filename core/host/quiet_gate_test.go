package host

import (
	"io"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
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
	gate := quietGate{store: storeWithWindow(t, windowAroundNoon()), now: quietNoon}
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
	gate := quietGate{store: storeWithWindow(t, windowAfterNoon()), now: quietNoon}
	notices := newGatewayNotices([]Deps{{Gateway: gateway, Admin: labeledAdmin{"chat"}}}, nil).withQuiet(gate)

	notices.Notify(t.Context(), "", state.HomeRef{ID: "home", Type: "forum"}, nil, "chan-1", i18n.English, accountNotice())

	if record := awaitNotice(t, gateway); record.notice.Code != contracts.CodeAccountFallback {
		t.Fatalf("delivered %+v, want the account fallback notice", record)
	}
}

func TestQuietGateLetsTheSignInNoticesThrough(t *testing.T) {
	gate := quietGate{store: storeWithWindow(t, windowAroundNoon()), now: quietNoon}
	for _, code := range []contracts.Code{contracts.CodeMCPSignInRequired, contracts.CodeConnectorSignIn, contracts.CodeConnectorSignInOAuth, contracts.CodeConnectorReconnect} {
		if gate.holds(contracts.Notice{Code: code}) {
			t.Fatalf("code %v is held in the quiet window, but the operator must act on it now", code)
		}
	}
	if !gate.holds(accountNotice()) {
		t.Fatal("an account notice is not held in the quiet window")
	}
}

func TestQuietWindowHoldsSessionNoticesOnTheGateway(t *testing.T) {
	gateway := newNoticeGateway()
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
	table := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	table.store = storeWithWindow(t, windowAroundNoon())
	table.register("s1", driver)

	table.Notify("s1", accountNotice())
	if held := len(driver.notices); held != 0 {
		t.Fatalf("%d notices queued for the gateway during the quiet window, want none", held)
	}

	table.store = storeWithWindow(t, windowAfterNoon())
	table.Notify("s1", accountNotice())
	if queued := len(driver.notices); queued != 1 {
		t.Fatalf("%d notices queued outside the quiet window, want one", queued)
	}
}
