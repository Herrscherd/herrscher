package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/noticefeed"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
)

const testSession = "sess-1"

type publishedEvent struct {
	session string
	event   contracts.Event
}

type socketRecorder struct {
	events []publishedEvent
}

func (r *socketRecorder) record(session string, event contracts.Event) {
	r.events = append(r.events, publishedEvent{session: session, event: event})
}

type noticeAudience func(session string, event contracts.Event)

func (a noticeAudience) Publish(session string, event contracts.Event) { a(session, event) }

func (noticeAudience) Listening() bool { return true }

func noticesHeardBy(heard func(session string, event contracts.Event)) *noticefeed.Feed {
	return noticefeed.New(noticeAudience(heard), sessionOwners(nil))
}

func unheardNotices() *noticefeed.Feed {
	return noticesHeardBy(func(string, contracts.Event) {})
}

func (r *socketRecorder) sink() *noticefeed.Feed { return noticesHeardBy(r.record) }

func assertNoticeOnSocket(t *testing.T, r *socketRecorder, code contracts.Code) {
	t.Helper()
	if len(r.events) != 1 {
		t.Fatalf("published %d events on the events socket, want exactly the notice", len(r.events))
	}
	got := r.events[0]
	if got.session != testSession || got.event.T != eventwire.EventNotice || got.event.Notice == nil || got.event.Notice.Code != code {
		t.Fatalf("published %+v, want notice code %d for session %q", got, code, testSession)
	}
}

func TestAccountFallbackNoticeIsPublishedOnTheEventSocketWithItsSession(t *testing.T) {
	recorder := &socketRecorder{}
	notices := newGatewayNotices([]Deps{{Gateway: newNoticeGateway(), Admin: labeledAdmin{"chat"}}}, recorder.sink())
	notice := contracts.Notice{Code: contracts.CodeAccountFallback, Args: []contracts.Arg{contracts.Text("From", "work"), contracts.Text("To", "perso")}}

	notices.Notify(t.Context(), testSession, home.Ref{ID: "home", Type: "forum"}, nil, "chan-1", i18n.English, notice)
	notices.Wait()

	assertNoticeOnSocket(t, recorder, contracts.CodeAccountFallback)
}

func TestAccountNoQuotaNoticeIsPublishedOnTheEventSocketWithItsSession(t *testing.T) {
	recorder := &socketRecorder{}
	notices := newGatewayNotices([]Deps{{Gateway: newNoticeGateway(), Admin: labeledAdmin{"chat"}}}, recorder.sink())
	notice := contracts.Notice{Code: contracts.CodeAccountNoQuota, Args: []contracts.Arg{contracts.Text("Backend", "vendor-a"), contracts.Text("Account", "work")}}

	notices.Notify(t.Context(), testSession, home.Ref{ID: "home", Type: "forum"}, nil, "chan-1", i18n.English, notice)
	notices.Wait()

	assertNoticeOnSocket(t, recorder, contracts.CodeAccountNoQuota)
}

func TestVendorOutageNoticeIsPublishedOnTheEventSocketWithItsSession(t *testing.T) {
	recorder := &socketRecorder{}
	notices := newGatewayNotices([]Deps{{Gateway: newNoticeGateway(), Admin: labeledAdmin{"chat"}}}, recorder.sink())
	notice := contracts.Notice{Code: contracts.CodeAgentVendorDown, Args: []contracts.Arg{contracts.Text("Backend", "vendor-a")}}

	notices.Notify(t.Context(), testSession, home.Ref{ID: "home", Type: "forum"}, nil, "chan-1", i18n.English, notice)
	notices.Wait()

	assertNoticeOnSocket(t, recorder, contracts.CodeAgentVendorDown)
}

func TestAgentFallbackDownNoticeIsPublishedOnTheEventSocketWithItsSession(t *testing.T) {
	recorder := &socketRecorder{}
	notices := newGatewayNotices([]Deps{{Gateway: newNoticeGateway(), Admin: labeledAdmin{"chat"}}}, recorder.sink())
	notice := contracts.Notice{Code: contracts.CodeAgentFallbackDown, Args: []contracts.Arg{contracts.Text("Vendor", "vendor-a"), contracts.Text("FallbackVendor", "vendor-b")}}

	notices.Notify(t.Context(), testSession, home.Ref{ID: "home", Type: "forum"}, nil, "chan-1", i18n.English, notice)
	notices.Wait()

	assertNoticeOnSocket(t, recorder, contracts.CodeAgentFallbackDown)
}

func TestSessionCINoticeIsPublishedOnTheEventSocketWithItsSession(t *testing.T) {
	recorder := &socketRecorder{}
	table := &sessionTable{notices: recorder.sink()}
	notice := contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text("Detail", "checks")}}

	table.Notify(t.Context(), testSession, notice)

	assertNoticeOnSocket(t, recorder, contracts.CodeUnexpected)
}

func TestNoticeWithoutSessionIsNotPublishedOnTheEventSocket(t *testing.T) {
	recorder := &socketRecorder{}
	notices := newGatewayNotices([]Deps{{Gateway: newNoticeGateway(), Admin: labeledAdmin{"chat"}}}, recorder.sink())
	notice := contracts.Notice{Code: contracts.CodeAccountFallback, Args: []contracts.Arg{contracts.Text("From", "work"), contracts.Text("To", "perso")}}

	notices.Notify(t.Context(), "", home.Ref{ID: "home", Type: "forum"}, nil, "chan-1", i18n.English, notice)
	notices.Wait()

	if len(recorder.events) != 0 {
		t.Fatalf("published %+v, want nothing: a notice without a session has no event on the socket", recorder.events)
	}
}
