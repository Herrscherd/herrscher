package schedule

import (
	"errors"
	"testing"
	"time"
)

func TestParseCronRejectsWhatIsNotAnExpression(t *testing.T) {
	for _, expr := range []string{
		"",
		"0 9 * *",
		"0 9 * * * *",
		"60 9 * * *",
		"0 24 * * *",
		"0 9 0 * *",
		"0 9 * 13 *",
		"0 9 * * 7",
		"*/0 9 * * *",
		"30-10 9 * * *",
		"a 9 * * *",
		"5/2 9 * * *",
	} {
		if _, err := parseCron(expr); err == nil {
			t.Errorf("parseCron(%q) accepted, want an error", expr)
		}
	}
}

func TestCronMatchesTheMinutesItDescribes(t *testing.T) {
	at := func(s string) time.Time {
		got, err := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
		if err != nil {
			t.Fatalf("bad fixture %q: %v", s, err)
		}
		return got
	}
	cases := []struct {
		expr string
		when string
		want bool
	}{
		{"* * * * *", "2026-08-25 13:37", true},
		{"0 9 * * *", "2026-08-25 09:00", true},
		{"0 9 * * *", "2026-08-25 09:01", false},
		{"*/15 * * * *", "2026-08-25 09:30", true},
		{"*/15 * * * *", "2026-08-25 09:31", false},
		{"0 9 * * 1-5", "2026-08-25 09:00", true},
		{"0 9 * * 1-5", "2026-08-29 09:00", false},
		{"0 0,12 * * *", "2026-08-25 12:00", true},
		{"0 0,12 * * *", "2026-08-25 06:00", false},
		{"0 9 1 * 1", "2026-08-01 09:00", true},
		{"0 9 1 * 1", "2026-08-24 09:00", true},
		{"0 9 1 * 1", "2026-08-25 09:00", false},
		{"0 9 */2 * 1-5", "2026-08-29 09:00", false},
		{"0 9 */2 * 1-5", "2026-08-25 09:00", true},
		{"0 9 */2 * 1-5", "2026-08-26 09:00", false},
	}
	for _, tc := range cases {
		spec, err := parseCron(tc.expr)
		if err != nil {
			t.Fatalf("parseCron(%q): %v", tc.expr, err)
		}
		if got := spec.matches(at(tc.when)); got != tc.want {
			t.Errorf("parseCron(%q).matches(%s) = %v, want %v", tc.expr, tc.when, got, tc.want)
		}
	}
}

func TestNextFindsTheFirstMatchingMinute(t *testing.T) {
	at := time.Date(2026, time.December, 7, 10, 0, 0, 0, time.UTC)
	got, err := Next(Schedule{Cron: "30 14 * * *"}, at)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, time.December, 7, 14, 30, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("Next = %s, want %s", got, want)
	}
}

func TestNextMovesToTheFollowingDayAfterTheLastWindow(t *testing.T) {
	at := time.Date(2026, time.December, 7, 14, 30, 0, 0, time.UTC)
	got, err := Next(Schedule{Cron: "30 14 * * *"}, at)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, time.December, 8, 14, 30, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("Next = %s, want %s", got, want)
	}
}

func TestNextFindsARareDayInsideTheLookahead(t *testing.T) {
	at := time.Date(2027, time.March, 1, 0, 0, 0, 0, time.UTC)
	got, err := Next(Schedule{Cron: "0 9 29 2 *"}, at)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2028, time.February, 29, 9, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("Next = %s, want %s", got, want)
	}
}

func TestNextRefusesAnImpossibleCronWithoutScanningMinutes(t *testing.T) {
	at := time.Date(2026, time.December, 7, 0, 0, 0, 0, time.UTC)
	_, err := Next(Schedule{Cron: "0 0 31 2 *"}, at)
	if !errors.Is(err, errCronNoWindow) {
		t.Fatalf("err = %v, want errCronNoWindow", err)
	}
}
