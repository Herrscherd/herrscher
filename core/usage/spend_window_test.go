package usage

import (
	"log/slog"
	"testing"
	"time"
)

func TestBucketVendorIsTheVendorWithTheMostCostAndTiesGoAlphabetical(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	records := []Record{
		{Time: now.Add(-time.Hour), Vendor: "zeta", Cost: 3},
		{Time: now.Add(-time.Hour), Vendor: "beta", Cost: 3},
		{Time: now.Add(-time.Hour), Vendor: "alpha", Cost: 2},
	}
	spend := Summarize(records, Range7d, now, AccountKey{})
	var leader string
	for _, bucket := range spend.Buckets {
		if bucket.Cost > 0 {
			leader = bucket.Vendor
		}
	}
	if leader != "beta" {
		t.Fatalf("bucket vendor = %q, want beta, the alphabetical first of the tied leaders", leader)
	}
}

func TestBucketVendorIsAbsentWhenTheBucketHasNoCost(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	records := []Record{{Time: now.Add(-time.Hour), Vendor: "alpha", In: 500}}
	for _, bucket := range Summarize(records, Range7d, now, AccountKey{}).Buckets {
		if bucket.Vendor != "" {
			t.Fatalf("bucket %v vendor = %q, want absent when no cost", bucket.Start, bucket.Vendor)
		}
	}
}

func TestPreviousCostIsTheCostOfTheWindowBeforeTheRequestedOne(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	ledger := Ledger{Dir: t.TempDir(), Now: func() time.Time { return now }, Log: slog.New(slog.DiscardHandler)}
	if err := ledger.Append(t.Context(), []Record{
		ledgerTurn("before", "", now.Add(-30*time.Hour)),
		ledgerTurn("older", "", now.Add(-50*time.Hour)),
		ledgerTurn("current", "", now.Add(-2*time.Hour)),
	}); err != nil {
		t.Fatal(err)
	}
	reporter := NewReporter(Needs{Ledger: ledger})
	got, covered := reporter.previousCost(Query{Range: Range24h}, now)
	if !covered || got != 2 {
		t.Fatalf("previousCost = %v, %v, want 2 from the turn of the window before, covered", got, covered)
	}
}

func TestPreviousCostIsAbsentBeyondTheLedgerRetention(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	reporter := NewReporter(Needs{Ledger: Ledger{Dir: t.TempDir(), Now: func() time.Time { return now }, Log: slog.New(slog.DiscardHandler)}})
	if _, covered := reporter.previousCost(Query{Range: Range90d}, now); covered {
		t.Fatal("previousCost covered a 90 day window whose previous period starts before the retention")
	}
}

func TestPreviousEndKeepsTheClockOfTheDayAndClampsTheMonth(t *testing.T) {
	now := time.Date(2026, 3, 31, 9, 30, 0, 0, time.UTC)
	if got, want := RangeMonth.previousEnd(now), time.Date(2026, 2, 28, 9, 30, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("previousEnd(month) = %v, want %v", got, want)
	}
	if got, want := Range24h.previousEnd(now), now.Add(-24*time.Hour); !got.Equal(want) {
		t.Fatalf("previousEnd(24h) = %v, want %v", got, want)
	}
}
