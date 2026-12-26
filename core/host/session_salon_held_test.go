package host

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestFollowOfASalonAnotherSessionHoldsArchivesNothing(t *testing.T) {
	st, table := followVerbFixture(t, false, nil)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "beta"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := st.FollowSessionGateway("beta", followProbeKind, audience.LevelAll, followProbeKind+"-salon-1", "", false); err != nil {
		t.Fatal(err)
	}
	_, err := sessionLeafFor("follow", sessionFollowLeaf(testSessionLeafNames(), st, table, followLanguage)).Run(context.Background(), followArgs(nil))
	if !errors.Is(err, errFollowSalonInUse) {
		t.Fatalf("follow onto beta's salon = %v, want errFollowSalonInUse", err)
	}
	if got := salonsOf(t, table).discarded; len(got) != 0 {
		t.Fatalf("follow archived %v, want the salon of another session left alone", got)
	}
}
