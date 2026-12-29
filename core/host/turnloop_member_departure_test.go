package host

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
)

const (
	departureOrgName = "vsk"
	choiceOrgConn    = "testbackend:max-1"
	choiceAlice      = "alice"
	choiceSession    = "revue"
)

func TestASessionOnAnOrgConnectionFinishesItsTurnThenStopsWhenThePersonLeaves(t *testing.T) {
	st := connectionTestState(t)
	if err := st.AddPerson(organisation.Person{ID: choiceAlice, Name: choiceAlice, Identities: []string{choiceAlice}}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateOrg(departureOrgName, choiceAlice); err != nil {
		t.Fatal(err)
	}
	const successorDigest = "successor-admin"
	if err := st.IssueInvite(departureOrgName, organisation.RoleAdmin, choiceAlice, organisation.InviteDigest(successorDigest), time.Now().Add(time.Hour), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AcceptInvite(organisation.InviteDigest(successorDigest), "bob", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.AttachConnection(choiceOrgConn, backendfixture.Kind, authz.LocalPersonID, false); err != nil {
		t.Fatal(err)
	}
	if err := st.MoveConnectionToOrg(choiceOrgConn, departureOrgName); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Name: choiceSession, Person: choiceAlice, Vendor: backendfixture.Kind, Connection: choiceOrgConn}, nil); err != nil {
		t.Fatal(err)
	}

	tap, agent := &socketTap{}, newStandInAgent()
	d := testDriver(driverNeeds{
		name:        choiceSession,
		link:        agent.link(),
		publish:     tap.record,
		keepsAccess: connectionview.KeepsAccess(st, choiceSession),
	})
	stop := startDriver(t.Context(), t, d)

	mustPush(t, d.Backlog, inputFrame("premier"))
	agent.awaitMessage(t)
	if err := st.LeaveOrg(departureOrgName, choiceAlice, false); err != nil {
		t.Fatal(err)
	}
	mustPush(t, d.Backlog, inputFrame("second"))
	agent.says <- contracts.Event{Body: contracts.ReplyEvent{Text: "fini"}}
	awaitSignal(t, pollEvery(t, time.Millisecond), "the message sent after the departure is refused", func() bool {
		return hasAbandonedEvent(tap.snapshot(), "second")
	})
	stop()

	if heard := len(agent.heard); heard != 0 {
		t.Fatalf("the agent heard %d events after the person left the organisation that owns the connection", heard)
	}
	tapped := tap.snapshot()
	if !slices.ContainsFunc(tapped, func(event contracts.Event) bool {
		return event.Body.Type() == contracts.EventReply && eventview.Of(event).Text == "fini"
	}) {
		t.Fatalf("the turn open at the departure did not reach its reply: %+v", tapped)
	}
	if !hasStoppedStatus(tapped, choiceSession) {
		t.Fatalf("no status naming session %q was emitted after the refusal: %+v", choiceSession, tapped)
	}
}

func hasStoppedStatus(events []contracts.Event, session string) bool {
	for index := range events {
		if events[index].Body.Type() == contracts.EventStatus && strings.Contains(eventview.Of(events[index]).Text, session) {
			return true
		}
	}
	return false
}
