package usage

import (
	"testing"
	"time"
	_ "time/tzdata"
)

func TestCalendarMonthStartsOnTheFirstDayOfTheMonth(t *testing.T) {
	now := time.Date(2026, time.December, 15, 13, 0, 0, 0, time.UTC)
	want := time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
	if got := RangeMonth.Since(now); !got.Equal(want) {
		t.Fatalf("since = %v, want %v", got, want)
	}
}

func TestRollingRangesCountBackFromNow(t *testing.T) {
	now := time.Date(2026, time.December, 15, 13, 0, 0, 0, time.UTC)
	if got, want := Range7d.Since(now), now.Add(-7*24*time.Hour); !got.Equal(want) {
		t.Fatalf("since = %v, want %v", got, want)
	}
}

func TestMonthIsParsedAndNamed(t *testing.T) {
	got, err := ParseRange("month")
	if err != nil || got != RangeMonth {
		t.Fatalf("ParseRange(month) = %v, %v", got, err)
	}
	if RangeMonth.String() != "month" {
		t.Fatalf("String = %q, want month", RangeMonth.String())
	}
}

func TestSummarizeSplitsTheMonthBySessionProject(t *testing.T) {
	records := []Record{
		{Session: "a", Project: "alpha", Cost: 2, In: 10},
		{Session: "b", Project: "beta", Cost: 3, Out: 5},
		{Session: "c", Cost: 1},
		{Session: "a", Project: "alpha", Cost: 9, Compaction: &Compaction{}},
	}
	now := time.Date(2026, time.December, 15, 13, 0, 0, 0, time.UTC)
	spend := Summarize(records, RangeMonth, now, AccountKey{})
	want := []ProjectShare{
		{Project: "beta", Cost: 3, Tokens: 5},
		{Project: "alpha", Cost: 2, Tokens: 10},
		{Project: "", Cost: 1},
	}
	if len(spend.Projects) != len(want) {
		t.Fatalf("projects = %+v, want %+v", spend.Projects, want)
	}
	for index := range want {
		if spend.Projects[index] != want[index] {
			t.Fatalf("projects[%d] = %+v, want %+v", index, spend.Projects[index], want[index])
		}
	}
}

func TestCalendarMonthFollowsTheZoneOfNow(t *testing.T) {
	zone := time.FixedZone("UTC+5", 5*60*60)
	now := time.Date(2026, time.December, 1, 3, 0, 0, 0, zone)
	want := time.Date(2026, time.December, 1, 0, 0, 0, 0, zone)
	if got := RangeMonth.Since(now); !got.Equal(want) {
		t.Fatalf("since = %v, want the local start of December %v (UTC is still November here)", got, want)
	}
}

func TestCalendarMonthBucketsStartAtLocalMidnight(t *testing.T) {
	zone := time.FixedZone("UTC+5", 5*60*60)
	now := time.Date(2026, time.December, 3, 12, 0, 0, 0, zone)
	spend := Summarize(nil, RangeMonth, now, AccountKey{})
	if len(spend.Buckets) != 3 {
		t.Fatalf("buckets = %d, want one per day from 1 to 3 December", len(spend.Buckets))
	}
	for index, day := range []int{1, 2, 3} {
		want := time.Date(2026, time.December, day, 0, 0, 0, 0, zone)
		if got := spend.Buckets[index].Start; !got.Equal(want) {
			t.Fatalf("bucket %d starts at %v, want %v", index, got, want)
		}
	}
}

func TestCalendarMonthCountsDaysAcrossTheSpringClockChange(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.March, 31, 12, 0, 0, 0, paris)
	spend := Summarize(nil, RangeMonth, now, AccountKey{})
	if len(spend.Buckets) != 31 {
		t.Fatalf("buckets = %d, want one per day from 1 to 31 March across the clock change", len(spend.Buckets))
	}
	want := time.Date(2026, time.March, 31, 0, 0, 0, 0, paris)
	if got := spend.Buckets[30].Start; !got.Equal(want) {
		t.Fatalf("bucket 30 starts at %v, want local midnight %v", got, want)
	}
}

func TestCalendarMonthStaysLocalWhenUTCHasMovedToTheNextYear(t *testing.T) {
	zone := time.FixedZone("UTC-5", -5*60*60)
	now := time.Date(2026, time.December, 31, 23, 30, 0, 0, zone)
	if now.UTC().Year() != 2027 {
		t.Fatalf("now in UTC = %v, want 1 January 2027", now.UTC())
	}
	want := time.Date(2026, time.December, 1, 0, 0, 0, 0, zone)
	if got := RangeMonth.Since(now); !got.Equal(want) {
		t.Fatalf("since = %v, want the local start of December %v", got, want)
	}
	spend := Summarize(nil, RangeMonth, now, AccountKey{})
	if len(spend.Buckets) != 31 {
		t.Fatalf("buckets = %d, want 31 days of December", len(spend.Buckets))
	}
}
