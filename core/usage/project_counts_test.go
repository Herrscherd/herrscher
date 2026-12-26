package usage

import (
	"context"
	"maps"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestCountProjectsCountsDistinctProjectsUnderTheAccountTheyRunOn(t *testing.T) {
	got := CountProjects([]Attachment{
		{Vendor: "cedar", Account: "work", Project: "alpha"},
		{Vendor: "cedar", Account: "work", Project: "alpha"},
		{Vendor: "cedar", Project: "beta"},
		{Vendor: "cedar", Account: "native", Project: "gamma"},
		{Vendor: "oak", Project: "alpha"},
	}, map[string]string{"cedar": "work"})

	want := map[AccountKey][]string{
		{Vendor: "cedar", Account: "work"}: {"alpha", "beta"},
		{Vendor: "cedar"}:                  {"gamma"},
		{Vendor: "oak"}:                    {"alpha"},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("CountProjects = %+v, want %+v", got, want)
	}
}

func TestCountProjectsShowsTheNameOfAProjectNotItsIdentity(t *testing.T) {
	got := CountProjects([]Attachment{
		{Vendor: "cedar", ProjectID: "p-1", Project: "beta"},
		{Vendor: "cedar", ProjectID: "p-1", Project: "alpha"},
		{Vendor: "cedar", Project: "gamma"},
	}, nil)
	if want := map[AccountKey][]string{{Vendor: "cedar"}: {"alpha", "gamma"}}; !maps.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("CountProjects = %+v, want %+v", got, want)
	}
}

func TestCountProjectsSkipsArchivedAndProjectlessSessions(t *testing.T) {
	got := CountProjects([]Attachment{
		{Vendor: "cedar", Project: "alpha", Archived: true},
		{Vendor: "cedar"},
		{Vendor: "cedar", ProjectID: "p-1"},
	}, nil)
	if len(got) != 0 {
		t.Fatalf("CountProjects = %+v, want no account", got)
	}
}

func TestReportGivesEachAccountItsProjectCount(t *testing.T) {
	reporter := limitedReporter(Needs{
		Ledger: Ledger{Dir: t.TempDir(), Now: fakeAt},
		ProjectCounts: func() map[AccountKey][]string {
			return map[AccountKey][]string{{Vendor: fakeKind, Account: "work"}: {"alpha", "beta", "gamma"}}
		},
	}, func(context.Context, contracts.ProbeAccess) (contracts.LimitReport, error) {
		return contracts.LimitReport{}, nil
	}, "work", "home")

	counts := make(map[string]int)
	for _, account := range reporter.Report(t.Context(), Query{Range: Range24h}).Limits {
		counts[account.Account] = account.ProjectCount()
	}

	if want := map[string]int{"work": 3, "home": 0}; !maps.Equal(counts, want) {
		t.Fatalf("project counts = %+v, want %+v", counts, want)
	}
}
