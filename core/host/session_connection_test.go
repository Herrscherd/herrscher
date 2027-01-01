package host

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
)

func TestASessionBoundToADeclaredConnectionBlocksItsRemoval(t *testing.T) {
	catalog := connectionTestCatalog(t)
	st := connectionTestState(t)
	addShareTestConnectionOwnedBy(t, st, "testbackend:work", authz.LocalPersonID)
	if err := st.SetDefaultConnection("testbackend:work", backendfixture.Kind, catalog.over(st).FoundIDs); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "revue", Vendor: backendfixture.Kind}, nil); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("revue")
	if _, err := connectionview.Bind(st, catalog.over(st), sess, time.Now()); err != nil {
		t.Fatal(err)
	}
	err := runConnection(WithLocalOperator(t.Context()), connectionTestRegistry(t, st, catalog, &relay.Hub{}, nil), "remove", nil, "testbackend:work")
	if !errors.Is(err, connection.ErrInUse) || !strings.Contains(err.Error(), "revue") {
		t.Fatalf("remove of a bound declared connection gave %v, want ErrConnectionInUse naming the session revue", err)
	}
	if len(connectionRowsOf(t, catalog, st)) != 1 {
		t.Fatal("the bound declared connection must still be listed after the refused remove")
	}
}
