package host

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	choiceOrgConn  = "testbackend:max-1"
	choicePersonal = "testbackend:max-2"
	choiceShared   = "testbackend:max-3"
	choiceAlice    = "alice"
	choiceBob      = "bob"
	choiceSession  = "revue"
	choiceOrgName  = "vsk"
)

func choiceFixture(t *testing.T) (connectionCatalog, *state.State) {
	t.Helper()
	catalog := connectionTestCatalog(t, "")
	createTestProfile(t, catalog, "max-1")
	createTestProfile(t, catalog, "max-2")
	createTestProfile(t, catalog, "max-3")
	st := connectionTestState(t)
	for _, person := range []string{choiceAlice, choiceBob} {
		if err := st.AddPerson(state.Person{ID: person, Name: person, Identities: []string{person}}); err != nil {
			t.Fatal(err)
		}
	}
	return catalog, st
}

func bindChoice(t *testing.T, catalog connectionCatalog, st *state.State, person string) string {
	t.Helper()
	if err := st.AddSessionInSlot(state.Session{Name: choiceSession, Person: person, Vendor: backendfixture.Kind}, nil); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession(choiceSession)
	bound, err := bindSessionConnection(clitext.NewMessages(), st, catalog, sess, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.RemoveSession(choiceSession); err != nil {
		t.Fatal(err)
	}
	return bound.Connection
}

func TestAnOrgConnectionIsProposedOnlyToItsMembers(t *testing.T) {
	catalog, st := choiceFixture(t)
	if err := st.CreateOrg(choiceOrgName, choiceAlice); err != nil {
		t.Fatal(err)
	}
	if err := st.AttachConnection(choiceOrgConn, backendfixture.Kind, state.LocalPersonID, false); err != nil {
		t.Fatal(err)
	}
	if err := st.MoveConnectionToOrg(choiceOrgConn, choiceOrgName); err != nil {
		t.Fatal(err)
	}
	if got := bindChoice(t, catalog, st, choiceAlice); got != choiceOrgConn {
		t.Fatalf("member bound %q, want the organisation connection %q", got, choiceOrgConn)
	}
	if got := bindChoice(t, catalog, st, choiceBob); got != "" {
		t.Fatalf("non-member bound %q, want no connection", got)
	}
}

func TestThePersonalDefaultComesBeforeTheOrgConnection(t *testing.T) {
	catalog, st := choiceFixture(t)
	if err := st.CreateOrg(choiceOrgName, choiceAlice); err != nil {
		t.Fatal(err)
	}
	if err := st.AttachConnection(choiceOrgConn, backendfixture.Kind, state.LocalPersonID, false); err != nil {
		t.Fatal(err)
	}
	if err := st.MoveConnectionToOrg(choiceOrgConn, choiceOrgName); err != nil {
		t.Fatal(err)
	}
	if err := st.AttachConnection(choicePersonal, backendfixture.Kind, choiceAlice, true); err != nil {
		t.Fatal(err)
	}
	if got := bindChoice(t, catalog, st, choiceAlice); got != choicePersonal {
		t.Fatalf("bound %q, want the personal default %q before the organisation connection", got, choicePersonal)
	}
}

func TestASharedConnectionComesBeforeTheOrgConnection(t *testing.T) {
	catalog, st := choiceFixture(t)
	if err := st.CreateOrg(choiceOrgName, choiceAlice); err != nil {
		t.Fatal(err)
	}
	if err := st.AttachConnection(choiceOrgConn, backendfixture.Kind, state.LocalPersonID, false); err != nil {
		t.Fatal(err)
	}
	if err := st.MoveConnectionToOrg(choiceOrgConn, choiceOrgName); err != nil {
		t.Fatal(err)
	}
	if err := st.AttachConnection(choiceShared, backendfixture.Kind, state.LocalPersonID, false); err != nil {
		t.Fatal(err)
	}
	share := state.Share{Connection: choiceShared, Kind: state.ShareToPerson, Target: choiceAlice, Level: contracts.LevelRead}
	if err := st.PutShare(share, catalog.liveness(clitext.NewMessages())); err != nil {
		t.Fatal(err)
	}
	if got := bindChoice(t, catalog, st, choiceAlice); got != choiceShared {
		t.Fatalf("bound %q, want the shared connection %q before the organisation connection", got, choiceShared)
	}
}
