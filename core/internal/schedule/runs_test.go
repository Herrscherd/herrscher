package schedule

import (
	"slices"
	"strconv"
	"testing"
	"time"
)

func TestRunsFollowStableReferenceForEveryStartPattern(t *testing.T) {
	for count := 1; count <= 6; count++ {
		for _, offsets := range startPatterns([]int{0, 10, 20, 30}, count) {
			checkRunOrder(t, offsets)
		}
	}
	for _, offsets := range startPatterns([]int{0, 10, 20, 30, 40}, 6) {
		checkRunOrder(t, offsets)
	}
}

func startPatterns(values []int, length int) [][]int {
	if length == 0 {
		return [][]int{nil}
	}
	var patterns [][]int
	for _, shorter := range startPatterns(values, length-1) {
		for _, value := range values {
			patterns = append(patterns, append(slices.Clone(shorter), value))
		}
	}
	return patterns
}

func checkRunOrder(t *testing.T, offsets []int) {
	t.Helper()
	schedules := make([]Schedule, len(offsets))
	var want []Run
	for index, offset := range offsets {
		name := "s" + strconv.Itoa(index)
		schedules[index] = Schedule{
			Name:      name,
			Task:      "revue",
			Every:     "1h",
			CreatedAt: utc(0).Add(-24*time.Hour + time.Duration(offset)*time.Minute).Format(time.RFC3339),
		}
		start := utc(0).Add(time.Duration(offset) * time.Minute)
		for hour := range 3 {
			want = append(want, Run{Schedule: name, At: start.Add(time.Duration(hour) * time.Hour)})
		}
	}
	slices.SortStableFunc(want, func(left, right Run) int {
		return left.At.Compare(right.At)
	})
	got, capped := Runs(schedules, utc(0), utc(3), 200)
	if capped || len(got) != len(want) {
		t.Fatalf("starts %v: %d handed, capped %v, want %d handed and not capped", offsets, len(got), capped, len(want))
	}
	for index := range want {
		if !got[index].At.Equal(want[index].At) || got[index].Schedule != want[index].Schedule {
			t.Fatalf("starts %v: run %d = %s at %v, want %s at %v", offsets, index, got[index].Schedule, got[index].At, want[index].Schedule, want[index].At)
		}
	}
}

func TestRunsReadsNoMoreRunsThanItHandsOver(t *testing.T) {
	const denseSchedules, wanted = 400, 200
	schedules := make([]Schedule, denseSchedules)
	for index := range schedules {
		schedules[index] = Schedule{Name: "dense-" + strconv.Itoa(index), Task: "revue", Every: "1m", CreatedAt: "2027-02-28T09:00:00Z"}
	}
	allocs := testing.AllocsPerRun(3, func() {
		runs, capped := Runs(schedules, utc(0), utc(6), wanted)
		if len(runs) != wanted || !capped {
			t.Fatalf("runs: %d handed, capped %v", len(runs), capped)
		}
	})
	if limit := float64(wanted); allocs > limit {
		t.Fatalf("Runs allocated %.0f times for %d dense schedules, want at most %.0f: the merge must stop at the global limit, not read the limit per schedule", allocs, denseSchedules, limit)
	}
}

func utc(hour int) time.Time {
	return time.Date(2027, 3, 1, hour, 0, 0, 0, time.UTC)
}
