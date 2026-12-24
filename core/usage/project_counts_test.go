package usage

import (
	"context"
	"maps"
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

	want := map[AccountKey]int{
		{Vendor: "cedar", Account: "work"}: 2,
		{Vendor: "cedar"}:                  1,
		{Vendor: "oak"}:                    1,
	}
	if !maps.Equal(got, want) {
		t.Fatalf("CountProjects = %+v, want %+v", got, want)
	}
}

func TestCountProjectsKnowsAProjectByItsIDThenByItsName(t *testing.T) {
	got := CountProjects([]Attachment{
		{Vendor: "cedar", ProjectID: "p-1", Project: "alpha"},
		{Vendor: "cedar", ProjectID: "p-1", Project: "renamed"},
		{Vendor: "cedar", Project: "gamma"},
	}, nil)
	if want := map[AccountKey]int{{Vendor: "cedar"}: 2}; !maps.Equal(got, want) {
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
		ProjectCounts: func() map[AccountKey]int {
			return map[AccountKey]int{{Vendor: fakeKind, Account: "work"}: 3}
		},
	}, func(context.Context, contracts.ProbeAccess) (contracts.LimitReport, error) {
		return contracts.LimitReport{}, nil
	}, "work", "home")

	counts := make(map[string]int)
	for _, account := range reporter.Report(t.Context(), Query{Range: Range24h}).Limits {
		counts[account.Account] = account.ProjectCount
	}

	if want := map[string]int{"work": 3, "home": 0}; !maps.Equal(counts, want) {
		t.Fatalf("project counts = %+v, want %+v", counts, want)
	}
}
