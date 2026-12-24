package approval

import (
	"errors"
	"testing"
	"time"
)

func clockAt(t *testing.T, raw string) ClockTime {
	t.Helper()
	clock, err := ParseClockTime(raw)
	if err != nil {
		t.Fatalf("ParseClockTime(%q): %v", raw, err)
	}
	return clock
}

func TestParseClockTimeAcceptsOnlyPaddedTimesOfDay(t *testing.T) {
	for _, raw := range []string{"7:00", "ab:cd", "2200", "", "-1:00", "+1:+2", "-0:00", "١٢:٠٠"} {
		if _, err := ParseClockTime(raw); !errors.Is(err, errClockFormat) {
			t.Fatalf("ParseClockTime(%q) gives %v, want the format error: it is not two digits per field", raw, err)
		}
	}
	for _, raw := range []string{"24:00", "12:60"} {
		if _, err := ParseClockTime(raw); !errors.Is(err, errClockRange) {
			t.Fatalf("ParseClockTime(%q) gives %v, want the range error", raw, err)
		}
	}
	if got := clockAt(t, "07:05").String(); got != "07:05" {
		t.Fatalf("07:05 renders as %q", got)
	}
}

func TestQuietHoursHoldsAcrossMidnightAndNotAtItsEnd(t *testing.T) {
	night := QuietHours{From: clockAt(t, "22:00"), To: clockAt(t, "07:00"), Set: true}
	at := func(hour, minute int) time.Time { return time.Date(2026, 12, 19, hour, minute, 0, 0, time.Local) }
	for _, inside := range []time.Time{at(22, 0), at(23, 30), at(0, 0), at(6, 59)} {
		if !night.Contains(inside) {
			t.Fatalf("the night window misses %v", inside)
		}
	}
	for _, outside := range []time.Time{at(21, 59), at(7, 0), at(12, 0)} {
		if night.Contains(outside) {
			t.Fatalf("the night window holds %v", outside)
		}
	}
	day := QuietHours{From: clockAt(t, "09:00"), To: clockAt(t, "10:00"), Set: true}
	if !day.Contains(at(9, 0)) || day.Contains(at(10, 0)) {
		t.Fatal("a window inside the day holds its start and not its end")
	}
	if (QuietHours{}).Contains(at(12, 0)) {
		t.Fatal("an unset window holds an instant")
	}
}

func TestQuietHoursEndAtTheNextToTime(t *testing.T) {
	night := QuietHours{From: clockAt(t, "22:00"), To: clockAt(t, "07:00"), Set: true}
	at := func(hour, minute, second int) time.Time {
		return time.Date(2026, 12, 19, hour, minute, second, 0, time.UTC)
	}
	for _, scene := range []struct {
		now  time.Time
		want time.Duration
	}{
		{at(23, 0, 0), 8 * time.Hour},
		{at(6, 59, 30), 30 * time.Second},
		{at(7, 0, 0), 24 * time.Hour},
	} {
		if got := night.UntilEnd(scene.now); got != scene.want {
			t.Fatalf("at %v the window ends in %v, want %v", scene.now, got, scene.want)
		}
	}
}

func TestAWindowThatEndsWhenItStartsIsRefused(t *testing.T) {
	for _, bounds := range [][2]string{{"22:00", "22:00"}, {"late", "07:00"}, {"22:00", "25:00"}} {
		_, err := ParseQuietHours(bounds[0], bounds[1])
		assertRefused(t, err, SettingQuietTime)
	}
}
