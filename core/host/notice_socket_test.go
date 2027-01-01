package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/noticefeed"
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

func noticesHeard(heard func(notice contracts.Notice)) *noticefeed.Feed {
	return noticesHeardBy(func(_ string, event contracts.Event) {
		if eventview.Of(event).Notice != nil {
			heard(*eventview.Of(event).Notice)
		}
	})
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
	if got.session != testSession || got.event.Body.Type() != contracts.EventNotice || eventview.Of(got.event).Notice == nil || eventview.Of(got.event).Notice.Code != code {
		t.Fatalf("published %+v, want notice code %d for session %q", got, code, testSession)
	}
}

func TestSessionCINoticeIsPublishedOnTheEventSocketWithItsSession(t *testing.T) {
	recorder := &socketRecorder{}
	table := &sessionTable{notices: recorder.sink()}
	notice := contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text("Detail", "checks")}}

	table.Notify(t.Context(), testSession, notice)

	assertNoticeOnSocket(t, recorder, contracts.CodeUnexpected)
}
