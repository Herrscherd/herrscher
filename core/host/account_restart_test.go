package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSetAccountWithoutADaemonSavesTheAccountAndRestartsNothing(t *testing.T) {
	homeWithProfile(t)
	st := sessionforgetest.StateWith(t, &state.Session{Person: authz.LocalPersonID, Vendor: backendfixture.Kind})
	reg := checkoutsRegistry(t, st)

	if _, err := dispatchText(WithLocalOperator(t.Context()), reg, []string{"session", "set-account", "--name", "alpha", "--profile", "perso"}); err != nil {
		t.Fatal(err)
	}
	if session, _ := st.FindSession("alpha"); session.Account != "perso" {
		t.Fatalf("account = %q, want perso", session.Account)
	}
}
