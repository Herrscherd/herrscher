package host

import (
	"context"
	"io"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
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
	d := newSessionDriver(clitext.NewMessages(), choiceSession, nil, make(chan contracts.Event, 1), make(chan contracts.Event, 1), io.Discard)
	d.keepsAccess = sessionKeepsAccess(st, choiceSession)
	tap := &socketTap{}
	d.emitTap = tap.record
	if err := st.LeaveOrg(departureOrgName, choiceAlice, false); err != nil {
		t.Fatal(err)
	}
	if _, _, started := d.prepareTurn(context.Background(), queued{ev: contracts.Event{T: eventwire.EventInput, Who: choiceAlice, Text: "refusé"}}); started {
		t.Fatal("a turn started after the member left")
	}
	if got := abandonedTexts(tap.snapshot()); len(got) != 1 || got[0] != "refusé" {
		t.Fatalf("abandoned %q, want the refused message", got)
	}
}

func TestAMessageRefusedByTheBudgetIsAbandoned(t *testing.T) {
	d := newSessionDriver(clitext.NewMessages(), "api", nil, make(chan contracts.Event, 1), make(chan contracts.Event, 1), io.Discard)
	d.gate = reasonGate{reason: pause.Cost}
	tap := &socketTap{}
	d.emitTap = tap.record
	if _, _, started := d.prepareTurn(context.Background(), queued{ev: contracts.Event{T: eventwire.EventInput, Who: "alice", Text: "budget"}}); started {
		t.Fatal("a turn started over the budget")
	}
	if got := abandonedTexts(tap.snapshot()); len(got) != 1 || got[0] != "budget" {
		t.Fatalf("abandoned %q, want the refused message", got)
	}
}
