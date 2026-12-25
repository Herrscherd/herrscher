package host

import (
	"context"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/state"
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

	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 4)
	var tapped []contracts.Event
	d := testDriver(driverNeeds{
		name:        choiceSession,
		link:        bridgelink.New(toBridge, fromBridge),
		publish:     func(e contracts.Event) { tapped = append(tapped, e) },
		keepsAccess: sessionKeepsAccess(st, choiceSession),
	})
	ctx := context.Background()

	if _, _, started := d.prepareTurn(ctx, backlog.Item{Event: contracts.Event{T: eventwire.EventInput, Who: choiceAlice, Text: "premier", TurnID: newTurnID()}}); !started {
		t.Fatal("the first turn was refused while the person was still a member")
	}
	if err := st.LeaveOrg(departureOrgName, choiceAlice, false); err != nil {
		t.Fatal(err)
	}
	if _, _, started := d.prepareTurn(ctx, backlog.Item{Event: contracts.Event{T: eventwire.EventInput, Who: choiceAlice, Text: "second", TurnID: newTurnID()}}); started {
		t.Fatal("a turn started after the person left the organisation that owns the connection")
	}
	if !hasStoppedStatus(tapped, choiceSession) {
		t.Fatalf("no status naming session %q was emitted after the refusal: %+v", choiceSession, tapped)
	}
}

func hasStoppedStatus(events []contracts.Event, session string) bool {
	for index := range events {
		if events[index].T == eventwire.EventStatus && strings.Contains(events[index].Text, session) {
			return true
		}
	}
	return false
}
