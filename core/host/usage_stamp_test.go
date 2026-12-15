package host

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestStampUsageTakesTheLiveAccountOfTheSession(t *testing.T) {
	now := time.Now().UTC()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind, Account: "pro"}, nil); err != nil {
		t.Fatal(err)
	}
	stored := state.Session{Person: state.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind, Account: "stale"}

	stamped := stampUsage([]usage.Record{{Time: now.Add(-time.Hour), Session: "alpha", Model: "opal", Cost: 2}}, st, stored, noTokenHeld)

	if len(stamped) != 1 || stamped[0].Vendor != backendfixture.Kind || stamped[0].Account != "pro" {
		t.Fatalf("stamped = %+v, want the live vendor and account", stamped)
	}
	source := sessionUsageSource(t, now)
	forPro := usageQuery{rng: usage.Range7d, account: usage.AccountKey{Vendor: backendfixture.Kind, Account: "pro"}}
	spend, _ := source.spend(stamped, forPro, now)
	if len(spend.Rows) != 1 || spend.Rows[0].Cost != 2 || spend.Cost != 2 {
		t.Errorf("--account pro spend = %+v, want the stamped turn in its row and its total", spend)
	}
	forStale := usageQuery{rng: usage.Range7d, account: usage.AccountKey{Vendor: backendfixture.Kind, Account: "stale"}}
	spend, _ = source.spend(stamped, forStale, now)
	if len(spend.Rows) != 0 || spend.Cost != 0 {
		t.Errorf("--account stale spend = %+v, want nothing: the live account wins", spend)
	}
}

func TestStampUsageFallsBackToTheStoredSessionWhenNotLive(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	stored := state.Session{Person: state.LocalPersonID, Name: "gone", Vendor: backendfixture.Kind, Account: "perso"}

	stamped := stampUsage([]usage.Record{{Session: "gone", Model: "gum", Cost: 1}}, st, stored, noTokenHeld)

	if stamped[0].Vendor != backendfixture.Kind || stamped[0].Account != "perso" {
		t.Errorf("stamped = %+v, want the stored vendor and account", stamped[0])
	}
}

func TestStampUsageLabelsTokenSpendByItsConnection(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind, Connection: "banyan:work"}, nil); err != nil {
		t.Fatal(err)
	}
	stored := state.Session{Person: state.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind, Connection: "banyan:work"}

	stamped := stampUsage([]usage.Record{{Session: "alpha", Model: "opal", Cost: 3}}, st, stored, func(connID string) bool {
		return connID == "banyan:work"
	})

	if stamped[0].Account != "connection:banyan:work" {
		t.Fatalf("account = %q, want the spend under its token connection", stamped[0].Account)
	}
}

func TestStampUsageKeepsAConnectionWithoutAStoredTokenUnlabelled(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind, Connection: "banyan:plain"}, nil); err != nil {
		t.Fatal(err)
	}
	stored := state.Session{Person: state.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind, Connection: "banyan:plain"}

	stamped := stampUsage([]usage.Record{{Session: "alpha", Model: "opal", Cost: 3}}, st, stored, noTokenHeld)

	if stamped[0].Account != "" {
		t.Fatalf("account = %q, want no label for a connection without a stored token", stamped[0].Account)
	}
}

func noTokenHeld(string) bool {
	return false
}
