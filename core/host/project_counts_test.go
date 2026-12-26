package host

import (
	"maps"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestASessionIsCountedFromWhatTheStateKeeps(t *testing.T) {
	sessions := []state.Session{
		{Name: "first", Vendor: "banyan", MemoryProject: "alpha", MemoryProjectID: "p-1"},
		{Name: "renamed", Vendor: "banyan", MemoryProject: "beta", MemoryProjectID: "p-1"},
		{Name: "home", Vendor: "banyan", Account: "home", MemoryProject: "alpha"},
		{Name: "old", Vendor: "banyan", MemoryProject: "gamma", Archived: true},
		{Name: "none", Vendor: "banyan"},
		{Name: "away", Vendor: "banyan", Host: "box", MemoryProject: "delta"},
		{Name: "away-home", Vendor: "banyan", Host: "box", Account: "home", MemoryProject: "epsilon"},
	}
	counts := projectCountsByAccount(sessions, []accounts.Profile{{Vendor: "banyan", Name: "work", Default: true}})
	want := map[usage.AccountKey]int{
		{Vendor: "banyan", Account: "work"}: 1,
		{Vendor: "banyan", Account: "home"}: 1,
	}
	if !maps.Equal(counts, want) {
		t.Fatalf("counts = %+v, want %+v", counts, want)
	}
}

func TestProjectCountsReadTheDefaultAccountOfTheStore(t *testing.T) {
	paying := payingAccounts(t, readsFrom(map[contracts.ProfileName]limitRead{
		"work": {used: 10},
	}), "work")
	if err := paying.store.SetDefault(t.Context(), backendfixture.Kind, "work"); err != nil {
		t.Fatalf("set default: %v", err)
	}
	paying.sessions = func() []state.Session {
		return []state.Session{
			{Name: "explicit", Vendor: backendfixture.Kind, Account: "work", MemoryProject: "alpha"},
			{Name: "default", Vendor: backendfixture.Kind, MemoryProject: "beta"},
			{Name: "native", Vendor: backendfixture.Kind, Account: "native", MemoryProject: "gamma"},
		}
	}
	counts := make(map[string]int)
	for key, count := range paying.projectCounts() {
		counts[key.Account] = count
	}
	if counts["work"] != 2 {
		t.Fatalf("work ProjectCount = %d, want 2 (explicit and default session): %+v", counts["work"], counts)
	}
	if counts[""] != 1 {
		t.Fatalf("native ProjectCount = %d, want 1: %+v", counts[""], counts)
	}
}
