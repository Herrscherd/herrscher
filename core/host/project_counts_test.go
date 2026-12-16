package host

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestProjectCountsByAccountCountsDistinctProjects(t *testing.T) {
	sessions := []state.Session{
		{Name: "a", Vendor: "claude", Account: "work", MemoryProject: "alpha"},
		{Name: "b", Vendor: "claude", Account: "work", MemoryProject: "alpha"},
		{Name: "c", Vendor: "claude", Account: "work", MemoryProject: "beta"},
		{Name: "d", Vendor: "claude", Account: "home", MemoryProject: "alpha"},
		{Name: "e", Vendor: "claude", Account: "work"},
	}
	counts := projectCountsByAccount(sessions, nil)
	want := map[usage.AccountKey]int{
		{Vendor: "claude", Account: "work"}: 2,
		{Vendor: "claude", Account: "home"}: 1,
	}
	if len(counts) != len(want) {
		t.Fatalf("counts = %+v, want %d accounts", counts, len(want))
	}
	for key, count := range want {
		if counts[key] != count {
			t.Fatalf("counts[%+v] = %d, want %d", key, counts[key], count)
		}
	}
}

func TestProjectCountsByAccountDeduplicatesOnProjectIDThenName(t *testing.T) {
	sessions := []state.Session{
		{Name: "a", Vendor: "claude", Account: "work", MemoryProject: "alpha", MemoryProjectID: "p-1"},
		{Name: "b", Vendor: "claude", Account: "work", MemoryProject: "renamed", MemoryProjectID: "p-1"},
		{Name: "c", Vendor: "claude", Account: "work", MemoryProject: "gamma"},
		{Name: "d", Vendor: "claude", Account: "work", MemoryProject: "gamma"},
	}
	counts := projectCountsByAccount(sessions, nil)
	key := usage.AccountKey{Vendor: "claude", Account: "work"}
	if len(counts) != 1 || counts[key] != 2 {
		t.Fatalf("counts = %+v, want 2 projects (one by id, one by name) on one account", counts)
	}
}

func TestProjectCountsByAccountSkipsArchivedAndProjectlessSessions(t *testing.T) {
	sessions := []state.Session{
		{Name: "live", Vendor: "claude", Account: "work", MemoryProject: "alpha"},
		{Name: "old", Vendor: "claude", Account: "work", MemoryProject: "beta", Archived: true},
		{Name: "none", Vendor: "claude", Account: "work"},
	}
	counts := projectCountsByAccount(sessions, nil)
	key := usage.AccountKey{Vendor: "claude", Account: "work"}
	if len(counts) != 1 || counts[key] != 1 {
		t.Fatalf("counts = %+v, want one project for the live session only", counts)
	}
}

func TestProjectCountsByAccountKeysSessionsLikeUsageKeysAccounts(t *testing.T) {
	profiles := []accounts.Profile{{Vendor: "claude", Name: "work", Default: true}}
	sessions := []state.Session{
		{Name: "default", Vendor: "claude", MemoryProject: "alpha"},
		{Name: "native", Vendor: "claude", Account: "native", MemoryProject: "beta"},
		{Name: "bare", Vendor: "codex", MemoryProject: "gamma"},
	}
	counts := projectCountsByAccount(sessions, profiles)
	want := map[usage.AccountKey]int{
		{Vendor: "claude", Account: "work"}: 1,
		{Vendor: "claude"}:                  1,
		{Vendor: "codex"}:                   1,
	}
	if len(counts) != len(want) {
		t.Fatalf("counts = %+v, want %d accounts", counts, len(want))
	}
	for key, count := range want {
		if counts[key] != count {
			t.Fatalf("counts[%+v] = %d, want %d: %+v", key, counts[key], count, counts)
		}
	}
}

func TestUsageRunReportsProjectCountsOnTheAccountsItReads(t *testing.T) {
	source := newFallbackSource(t, readsFrom(map[contracts.ProfileName]limitRead{
		"work": {used: 10},
	}), "work")
	if err := source.accounts.SetDefault(t.Context(), backendfixture.Kind, "work"); err != nil {
		t.Fatalf("set default: %v", err)
	}
	now := time.Date(2026, time.November, 9, 12, 0, 0, 0, time.UTC)
	source.ledger = usage.Ledger{Dir: t.TempDir(), Now: func() time.Time { return now }}
	source.projectSessions = func() []state.Session {
		return []state.Session{
			{Name: "explicit", Vendor: backendfixture.Kind, Account: "work", MemoryProject: "alpha"},
			{Name: "default", Vendor: backendfixture.Kind, MemoryProject: "beta"},
			{Name: "native", Vendor: backendfixture.Kind, Account: "native", MemoryProject: "gamma"},
		}
	}
	snapshot := source.run(t.Context(), usageQuery{rng: usage.Range24h})
	counts := make(map[string]int)
	for _, account := range snapshot.Limits {
		counts[account.Account] = account.ProjectCount
	}
	if counts["work"] != 2 {
		t.Fatalf("work ProjectCount = %d, want 2 (explicit and default session): %+v", counts["work"], snapshot.Limits)
	}
	if counts[""] != 1 {
		t.Fatalf("native ProjectCount = %d, want 1: %+v", counts[""], snapshot.Limits)
	}
}
