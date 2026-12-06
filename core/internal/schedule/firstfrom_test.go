package schedule

import (
	"testing"
	"time"
)

func TestFirstFromRendsTheFirstWindowAtOrAfterTheInstant(t *testing.T) {
	daily := Schedule{Every: "24h", LastRun: "2026-08-01T09:00:00Z", CreatedAt: "2026-08-01T09:00:00Z"}
	cron := Schedule{Cron: "0 9 * * *", CreatedAt: "2026-08-01T09:00:00Z"}
	cases := []struct {
		name  string
		sched Schedule
		from  string
		want  string
	}{
		{"every, instant mid-window", daily, "2026-08-25T12:00:00Z", "2026-08-26T09:00:00Z"},
		{"every, instant on a window", daily, "2026-08-25T09:00:00Z", "2026-08-25T09:00:00Z"},
		{"every, instant before the anchor", daily, "2026-07-30T00:00:00Z", "2026-08-02T09:00:00Z"},
		{"every, instant just after a window", daily, "2026-08-25T09:00:01Z", "2026-08-26T09:00:00Z"},
		{"cron, instant on a window", cron, "2026-08-25T09:00:00Z", "2026-08-25T09:00:00Z"},
		{"cron, instant just after a window", cron, "2026-08-25T09:00:30Z", "2026-08-26T09:00:00Z"},
	}
	for _, tc := range cases {
		from, err := time.Parse(time.RFC3339, tc.from)
		if err != nil {
			t.Fatalf("%s: bad fixture: %v", tc.name, err)
		}
		want, err := time.Parse(time.RFC3339, tc.want)
		if err != nil {
			t.Fatalf("%s: bad fixture: %v", tc.name, err)
		}
		got, err := FirstFrom(tc.sched, from)
		if err != nil {
			t.Errorf("%s: FirstFrom = %v", tc.name, err)
			continue
		}
		if !got.Equal(want) {
			t.Errorf("%s: FirstFrom = %s, want %s", tc.name, got.UTC(), want.UTC())
		}
	}
}

func TestFirstFromRefusesAScheduleWithNoAnchorOrCadence(t *testing.T) {
	from := time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC)
	if _, err := FirstFrom(Schedule{Every: "1h"}, from); err == nil {
		t.Error("FirstFrom on a schedule with no anchor accepted, want an error")
	}
	if _, err := FirstFrom(Schedule{CreatedAt: "2026-08-01T09:00:00Z"}, from); err == nil {
		t.Error("FirstFrom on a schedule with no cadence accepted, want an error")
	}
}
