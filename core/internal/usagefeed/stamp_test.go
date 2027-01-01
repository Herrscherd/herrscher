package usagefeed

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestStampUsageTakesTheLiveAccountOfTheSession(t *testing.T) {
	now := time.Now().UTC()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind, Account: "pro"}, nil); err != nil {
		t.Fatal(err)
	}
	stored := state.Session{Person: authz.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind, Account: "stale"}

	stamped := Stamp([]usage.Record{{Time: now.Add(-time.Hour), Session: "alpha", Model: "opal", Cost: 2}}, st, stored, noTokenHeld)

	if len(stamped) != 1 || stamped[0].Vendor != backendfixture.Kind || stamped[0].Account != "pro" {
		t.Fatalf("stamped = %+v, want the live vendor and account", stamped)
	}
}

func TestStampUsageFallsBackToTheStoredSessionWhenNotLive(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	stored := state.Session{Person: authz.LocalPersonID, Name: "gone", Vendor: backendfixture.Kind, Account: "perso"}

	stamped := Stamp([]usage.Record{{Session: "gone", Model: "gum", Cost: 1}}, st, stored, noTokenHeld)

	if stamped[0].Vendor != backendfixture.Kind || stamped[0].Account != "perso" {
		t.Errorf("stamped = %+v, want the stored vendor and account", stamped[0])
	}
}

func TestStampUsageKeepsTheSpendOfAHostOffTheAccountOfThisMachine(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	stored := state.Session{Person: authz.LocalPersonID, Name: "away", Vendor: backendfixture.Kind, Host: "box", Account: "perso"}

	stamped := Stamp([]usage.Record{{Session: "away", Model: "opal", Cost: 3}}, st, stored, noTokenHeld)

	if stamped[0].Account != "host:box:perso" {
		t.Fatalf("account = %q, want the account of the host", stamped[0].Account)
	}
}

func TestStampUsageLabelsTokenSpendByItsConnection(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind, Connection: "banyan:work"}, nil); err != nil {
		t.Fatal(err)
	}
	stored := state.Session{Person: authz.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind, Connection: "banyan:work"}

	stamped := Stamp([]usage.Record{{Session: "alpha", Model: "opal", Cost: 3}}, st, stored, func(connID string) bool {
		return connID == "banyan:work"
	})

	if stamped[0].Account != "connection:banyan:work" {
		t.Fatalf("account = %q, want the spend under its token connection", stamped[0].Account)
	}
}

func TestStampUsageKeepsAConnectionWithoutAStoredTokenUnlabelled(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind, Connection: "banyan:plain"}, nil); err != nil {
		t.Fatal(err)
	}
	stored := state.Session{Person: authz.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind, Connection: "banyan:plain"}

	stamped := Stamp([]usage.Record{{Session: "alpha", Model: "opal", Cost: 3}}, st, stored, noTokenHeld)

	if stamped[0].Account != "" {
		t.Fatalf("account = %q, want no label for a connection without a stored token", stamped[0].Account)
	}
}

func noTokenHeld(string) bool {
	return false
}

const stampedConnection = "testbackend:work"

func TestStampUsageAttributesThePersonAndTheConnection(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	stored := state.Session{Name: "alpha", Vendor: backendfixture.Kind, Person: "ana", Connection: stampedConnection}

	stamped := Stamp([]usage.Record{{Session: "alpha", Model: "opal", Cost: 1}}, st, stored, noTokenHeld)

	if stamped[0].Person != "ana" || stamped[0].Connection != stampedConnection {
		t.Fatalf("stamped = %+v, want the session's person and connection", stamped[0])
	}
}
