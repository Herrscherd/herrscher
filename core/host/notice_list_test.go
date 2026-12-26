package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/ciloop"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

type noticeListFixture struct {
	store   *state.State
	notices *sessionNotices
	family  noticeFamily
}

func newNoticeListFixture(t *testing.T) noticeListFixture {
	t.Helper()
	store := twoPersonState(t)
	notices := &sessionNotices{}
	notices.withOwners(store.PersonOfSession)
	return noticeListFixture{
		store:   store,
		notices: notices,
		family:  noticeFamily{store: store, sessions: &sessionTable{notices: notices}},
	}
}

func (f noticeListFixture) asOperator() context.Context {
	return authz.WithPrincipal(withCallerHolder(context.Background(), authz.Human(authz.RoleOwner)), authz.Principal{ID: authz.LocalPrincipal})
}

func (f noticeListFixture) asPerson(person string) context.Context {
	return authz.WithPrincipal(context.Background(), authz.Principal{ID: person})
}

func (f noticeListFixture) asSession(session string) context.Context {
	return authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session))
}

func (f noticeListFixture) listed(ctx context.Context, t *testing.T) []noticeEntry {
	t.Helper()
	result, err := f.family.listRun(ctx, contracts.Input{})
	if err != nil {
		t.Fatal(err)
	}
	listing, ok := result.Data().(noticeListing)
	if !ok {
		t.Fatalf("list data is %T, want noticeListing", result.Data())
	}
	return listing.entries
}

func redCheckOf(session string) contracts.Notice {
	return checksRedNotice(session, contracts.PullRequest{}, ciloop.Red{Check: "unit", Failed: 1, Total: 3, Counted: true})
}

func TestTheCIRedNoticeIsListedForTheOwnerOfItsSessionOnly(t *testing.T) {
	f := newNoticeListFixture(t)
	f.notices.fleetAbout("alpha", redCheckOf("alpha"))
	if got := len(f.listed(f.asPerson("ana"), t)); got != 1 {
		t.Fatalf("owner sees %d entries, want the CI red", got)
	}
	if got := len(f.listed(f.asPerson("bob"), t)); got != 0 {
		t.Fatalf("another person sees %d entries, want none", got)
	}
	if got := len(f.listed(f.asOperator(), t)); got != 1 {
		t.Fatalf("the owner role sees %d entries, want the CI red", got)
	}
}

func TestADeletedSessionsAnnouncementStaysWithItsOwner(t *testing.T) {
	f := newNoticeListFixture(t)
	f.notices.Announce("beta", contracts.Notice{Code: contracts.CodeSessionPRMerged})
	f.notices.withOwners(func(string) string { return "" })
	if got := len(f.listed(f.asPerson("ana"), t)); got != 0 {
		t.Fatalf("another person sees %d entries of a deleted session, want none", got)
	}
	if got := len(f.listed(f.asPerson("bob"), t)); got != 1 {
		t.Fatalf("the owner of the deleted session sees %d entries, want 1", got)
	}
}

func TestAnEntryWithoutAnOwnerIsSeenOnlyByTheOwnerRole(t *testing.T) {
	f := newNoticeListFixture(t)
	f.notices.withOwners(nil)
	f.notices.Announce("alpha", contracts.Notice{Code: contracts.CodeSessionPRMerged})
	if got := len(f.listed(f.asPerson("ana"), t)); got != 0 {
		t.Fatalf("a person sees %d entries without an owner, want none", got)
	}
	if got := len(f.listed(f.asOperator(), t)); got != 1 {
		t.Fatalf("the owner role sees %d entries without an owner, want 1", got)
	}
}

func TestASessionCallerSeesOnlyItsOwnSubtree(t *testing.T) {
	f := newNoticeListFixture(t)
	f.notices.Announce("alpha", contracts.Notice{Code: contracts.CodeSessionPRMerged})
	f.notices.Announce("beta", contracts.Notice{Code: contracts.CodeSessionPRMerged})
	entries := f.listed(f.asSession("alpha"), t)
	if len(entries) != 1 || entries[0].Session != "alpha" {
		t.Fatalf("session alpha sees %v, want only its own entry", entries)
	}
}

func TestAFleetNoticeIsNotListedForASessionCaller(t *testing.T) {
	f := newNoticeListFixture(t)
	f.notices.fleet(contracts.Notice{Code: contracts.CodeHostOffline})
	if got := len(f.listed(f.asSession("alpha"), t)); got != 0 {
		t.Fatalf("a session caller sees %d fleet notices, want none", got)
	}
	if got := len(f.listed(f.asPerson("ana"), t)); got != 1 {
		t.Fatalf("a person sees %d fleet notices, want 1", got)
	}
}

func TestTheMemoryCeilingReachesTheListWithItsOwnerAndHost(t *testing.T) {
	f := newNoticeListFixture(t)
	h := &hub{st: &state.State{}, messages: clitext.NewMessages(), lang: i18n.English, eventPublisher: f.notices.emit}
	ceiling := &supervisor.MemoryCeilingError{Cause: errors.New("signal: killed")}
	h.reportSessionFailure(supervisor.Session{Name: "alpha", Host: "box"}, supervisor.StageExited, ceiling)

	entries := f.listed(f.asPerson("ana"), t)
	if len(entries) != 1 || entries[0].Notice == nil {
		t.Fatalf("owner sees %v, want the memory ceiling notice", entries)
	}
	requireCode(t, *entries[0].Notice, contracts.CodeMemoryCeiling)
	if args := requireArgNames(t, *entries[0].Notice, clitext.ParamName, clitext.ParamHost); args[clitext.ParamHost] != "box" {
		t.Fatalf("the ceiling names host %q, want box", args[clitext.ParamHost])
	}
	if got := len(f.listed(f.asPerson("bob"), t)); got != 0 {
		t.Fatalf("another person sees %d memory ceilings, want none", got)
	}
}

func completedTurn(files int) contracts.Event {
	count := files
	return contracts.Event{T: eventwire.EventReply, Done: true, Summary: &contracts.TurnSummary{Files: &count, ReadyToPush: true}}
}

func TestACompletedTurnIsListedAsItsSummary(t *testing.T) {
	f := newNoticeListFixture(t)
	f.notices.emit("alpha", completedTurn(2))
	entries := f.listed(f.asPerson("ana"), t)
	if len(entries) != 1 || entries[0].Summary == nil || entries[0].Notice != nil {
		t.Fatalf("listed %v, want one summary entry", entries)
	}
	if *entries[0].Summary.Files != 2 {
		t.Fatalf("files = %d, want 2", *entries[0].Summary.Files)
	}
}

func TestALaterCompletedTurnReplacesTheSummaryOfTheSameSession(t *testing.T) {
	f := newNoticeListFixture(t)
	f.notices.emit("alpha", completedTurn(2))
	f.notices.emit("alpha", completedTurn(5))
	entries := f.listed(f.asPerson("ana"), t)
	if len(entries) != 1 || *entries[0].Summary.Files != 5 {
		t.Fatalf("listed %v, want only the last summary with 5 files", entries)
	}
}

func TestASummaryDoesNotReplaceANoticeOfTheSameSession(t *testing.T) {
	f := newNoticeListFixture(t)
	f.notices.Announce("alpha", contracts.Notice{Code: contracts.CodeSessionPRMerged})
	f.notices.emit("alpha", completedTurn(1))
	f.notices.emit("alpha", completedTurn(3))
	entries := f.listed(f.asPerson("ana"), t)
	if len(entries) != 2 || entries[0].Notice == nil {
		t.Fatalf("listed %v, want the notice then the last summary", entries)
	}
}

func TestAnInterruptedTurnIsNotListed(t *testing.T) {
	f := newNoticeListFixture(t)
	event := completedTurn(1)
	event.Outcome = contracts.TurnInterrupted
	f.notices.emit("alpha", event)
	if got := len(f.listed(f.asPerson("ana"), t)); got != 0 {
		t.Fatalf("an interrupted turn is listed %d times, want none", got)
	}
}
