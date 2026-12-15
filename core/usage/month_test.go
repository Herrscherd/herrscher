package usage

import (
	"testing"
	"time"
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
