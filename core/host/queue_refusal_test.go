package host

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
)

func TestAMessageRefusedBecauseTheMemberLeftIsAbandoned(t *testing.T) {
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
	if err := st.LeaveOrg(departureOrgName, choiceAlice, false); err != nil {
		t.Fatal(err)
	}
	agent.neverHears(t, d, inputFrame("refusé"), tap)
	if got := abandonedTexts(tap.snapshot()); len(got) != 1 || got[0] != "refusé" {
		t.Fatalf("abandoned %q, want the refused message", got)
	}
}

func TestAMessageRefusedByTheBudgetIsAbandoned(t *testing.T) {
	tap, agent := &socketTap{}, newStandInAgent()
	d := testDriver(driverNeeds{
		name:    "api",
		link:    agent.link(),
		publish: tap.record,
		gate:    fixedGate{reason: pause.Cost},
	})
	agent.neverHears(t, d, inputFrame("budget"), tap)
	if got := abandonedTexts(tap.snapshot()); len(got) != 1 || got[0] != "budget" {
		t.Fatalf("abandoned %q, want the refused message", got)
	}
}
