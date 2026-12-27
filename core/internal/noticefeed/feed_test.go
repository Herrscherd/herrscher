package noticefeed_test

import (
	"fmt"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/noticefeed"
)

type heard struct {
	session string
	event   contracts.Event
}

type audience struct {
	listening bool
	heard     []heard
}

func (a *audience) Publish(session string, event contracts.Event) {
	a.heard = append(a.heard, heard{session: session, event: event})
}

func (a *audience) Listening() bool { return a.listening }

func ownerBySession(session string) string { return "owner-of-" + session }

func merged() contracts.Notice { return contracts.Notice{Code: contracts.CodeSessionPRMerged} }

func completedTurn(files int) contracts.Event {
	return contracts.Event{T: eventwire.EventReply, Done: true, Summary: &contracts.TurnSummary{Files: new(files), ReadyToPush: true}}
}

func TestTheRecentAnnouncementsKeepTheLastTwoHundredInOrder(t *testing.T) {
	const bound = 200
	feed := noticefeed.New(&audience{}, ownerBySession)
	for index := range bound + 1 {
		feed.Announce(fmt.Sprintf("s%d", index), merged())
	}
	recent := feed.Recent()
	if len(recent) != bound {
		t.Fatalf("kept %d announcements, want %d", len(recent), bound)
	}
	if recent[0].Session != "s1" || recent[len(recent)-1].Session != fmt.Sprintf("s%d", bound) {
		t.Fatalf("kept %q to %q, want s1 to s%d", recent[0].Session, recent[len(recent)-1].Session, bound)
	}
}

func TestAnAnnouncementIsHeardUnderItsSessionAndKeptWithItsOwner(t *testing.T) {
	listeners := &audience{}
	feed := noticefeed.New(listeners, ownerBySession)

	feed.Announce("alpha", merged())

	if len(listeners.heard) != 1 || listeners.heard[0].session != "alpha" || listeners.heard[0].event.T != eventwire.EventNotice {
		t.Fatalf("heard %+v, want the notice under alpha", listeners.heard)
	}
	recent := feed.Recent()
	if len(recent) != 1 || recent[0].Owner != "owner-of-alpha" || recent[0].Notice.Code != contracts.CodeSessionPRMerged || recent[0].At.IsZero() {
		t.Fatalf("kept %+v, want the dated notice with the owner of alpha", recent)
	}
}

func TestAnAnnouncementWithoutASessionTellsNobody(t *testing.T) {
	listeners := &audience{}
	feed := noticefeed.New(listeners, ownerBySession)

	feed.Announce("", merged())

	if len(listeners.heard) != 0 || len(feed.Recent()) != 0 {
		t.Fatalf("heard %+v and kept %+v, want nothing", listeners.heard, feed.Recent())
	}
}

func TestAFleetNoticeIsHeardByAllAndKeepsTheSessionItIsAbout(t *testing.T) {
	listeners := &audience{}
	feed := noticefeed.New(listeners, ownerBySession)

	feed.Fleet(merged())
	feed.FleetAbout("alpha", merged())

	for _, told := range listeners.heard {
		if told.session != "" {
			t.Fatalf("heard under %q, want the whole fleet", told.session)
		}
	}
	recent := feed.Recent()
	if len(recent) != 2 || recent[0].Session != "" || recent[0].Owner != "" || recent[1].Session != "alpha" || recent[1].Owner != "owner-of-alpha" {
		t.Fatalf("kept %+v, want one of the fleet, then one of alpha", recent)
	}
}

func TestALaterCompletedTurnReplacesTheSummaryOfTheSameSession(t *testing.T) {
	feed := noticefeed.New(&audience{}, ownerBySession)
	feed.Announce("alpha", merged())
	feed.Publish("alpha", completedTurn(2))
	feed.Publish("beta", completedTurn(1))
	feed.Publish("alpha", completedTurn(5))

	recent := feed.Recent()
	if len(recent) != 3 || recent[0].Notice == nil || recent[1].Session != "beta" || *recent[2].Summary.Files != 5 {
		t.Fatalf("kept %+v, want the notice, the turn of beta, then the last turn of alpha", recent)
	}
}

func TestATurnThatDidNotCompleteIsHeardButNotKept(t *testing.T) {
	interrupted := completedTurn(1)
	interrupted.Outcome = contracts.TurnInterrupted
	unfinished := completedTurn(1)
	unfinished.Done = false
	listeners := &audience{}
	feed := noticefeed.New(listeners, ownerBySession)

	feed.Publish("alpha", interrupted)
	feed.Publish("alpha", unfinished)

	if len(listeners.heard) != 2 || len(feed.Recent()) != 0 {
		t.Fatalf("heard %d events and kept %+v, want both heard and none kept", len(listeners.heard), feed.Recent())
	}
}

func TestTheFeedIsReadyOnceSomebodyListens(t *testing.T) {
	listeners := &audience{}
	feed := noticefeed.New(listeners, ownerBySession)
	if feed.Ready() {
		t.Fatal("ready before anybody listens")
	}
	listeners.listening = true
	if !feed.Ready() {
		t.Fatal("not ready while somebody listens")
	}
}

func TestANilFeedIsSilent(t *testing.T) {
	var feed *noticefeed.Feed
	feed.Announce("alpha", merged())
	feed.Fleet(merged())
	if feed.Ready() || feed.Recent() != nil {
		t.Fatal("a nil feed must have nobody to tell and nothing to show")
	}
}
