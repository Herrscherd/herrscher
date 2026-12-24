package host

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestStampUsageTakesTheLiveProjectOfTheSession(t *testing.T) {
	now := time.Now().UTC()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind, Project: "herrscher"}, nil); err != nil {
		t.Fatal(err)
	}
	stored := state.Session{Person: authz.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind, Project: "stale"}

	stamped := stampUsage([]usage.Record{{Time: now, Session: "alpha", Model: "opal", Cost: 2}}, st, stored, noTokenHeld)

	if len(stamped) != 1 || stamped[0].Project != "herrscher" {
		t.Fatalf("stamped = %+v, want the live project", stamped)
	}
}
