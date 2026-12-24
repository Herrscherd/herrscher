package host

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestASessionBoundToTheDefaultConnectionKeepsItUntilItCloses(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	createTestProfile(t, catalog, "max-1")
	createTestProfile(t, catalog, "max-2")
	st := connectionTestState(t)
	if err := st.SetDefaultConnection("testbackend:max-1", backendfixture.Kind, catalog.over(st).FoundIDs); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "revue", Vendor: backendfixture.Kind}, nil); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("revue")
	bound, err := bindSessionConnection(st, catalog.over(st), sess, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if bound.Connection != "testbackend:max-1" {
		t.Fatalf("session connection = %q, want the default banyan:max-1", bound.Connection)
	}
	if err = st.SetDefaultConnection("testbackend:max-2", backendfixture.Kind, catalog.over(st).FoundIDs); err != nil {
		t.Fatal(err)
	}
	sess, _ = st.FindSession("revue")
	again, err := bindSessionConnection(st, catalog.over(st), sess, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if again.Connection != "testbackend:max-1" {
		t.Fatalf("session connection = %q after the default moved, want the bound banyan:max-1 kept", again.Connection)
	}
	if persisted, _ := st.FindSession("revue"); persisted.Connection != "testbackend:max-1" {
		t.Fatalf("persisted connection = %q, want banyan:max-1", persisted.Connection)
	}
}

func TestASessionBoundToADeclaredConnectionBlocksItsRemoval(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	st := connectionTestState(t)
	if _, err := addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), i18n.English, st, catalog.over(st), connectionInput(map[string]string{connRefParam: "testbackend:work"})); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDefaultConnection("testbackend:work", backendfixture.Kind, catalog.over(st).FoundIDs); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "revue", Vendor: backendfixture.Kind}, nil); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("revue")
	if _, err := bindSessionConnection(st, catalog.over(st), sess, time.Now()); err != nil {
		t.Fatal(err)
	}
	err := removeConnection(clitext.NewMessages(), st, catalog.over(st), connectionInput(map[string]string{connRefParam: "testbackend:work"}))
	if !errors.Is(err, connection.ErrInUse) || !strings.Contains(err.Error(), "revue") {
		t.Fatalf("remove of a bound declared connection gave %v, want ErrConnectionInUse naming the session revue", err)
	}
	if len(connectionRowsOf(t, catalog, st)) != 1 {
		t.Fatal("the bound declared connection must still be listed after the refused remove")
	}
}
