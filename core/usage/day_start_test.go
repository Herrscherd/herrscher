package usage

import (
	"testing"
	"time"
)

func TestDayStartIsLocalMidnightAtTheInstantOfMidnight(t *testing.T) {
	zone := time.FixedZone("UTC+2", 2*60*60)
	midnight := time.Date(2026, time.December, 16, 0, 0, 0, 0, zone)
	if got := DayStart(midnight); !got.Equal(midnight) {
		t.Fatalf("DayStart(00:00:00.000) = %v, want %v", got, midnight)
	}
}

func TestDayStartStaysOnTheDayBeforeTheLastNanosecond(t *testing.T) {
	zone := time.FixedZone("UTC+2", 2*60*60)
	justBeforeMidnight := time.Date(2026, time.December, 15, 23, 59, 59, 999_999_999, zone)
	want := time.Date(2026, time.December, 15, 0, 0, 0, 0, zone)
	if got := DayStart(justBeforeMidnight); !got.Equal(want) {
		t.Fatalf("DayStart(23:59:59.999999999) = %v, want %v", got, want)
	}
}

func TestDayStartIsMidnightOfTheLocationOfNowNotUTC(t *testing.T) {
	zone := time.FixedZone("UTC-5", -5*60*60)
	now := time.Date(2026, time.December, 16, 0, 30, 0, 0, zone)
	want := time.Date(2026, time.December, 16, 0, 0, 0, 0, zone)
	if got := DayStart(now); !got.Equal(want) {
		t.Fatalf("DayStart(00:30 local) = %v, want local midnight %v", got, want)
	}
	if utcMidnight := time.Date(2026, time.December, 16, 0, 0, 0, 0, time.UTC); DayStart(now).Equal(utcMidnight) {
		t.Fatalf("DayStart used UTC midnight %v instead of the local one", utcMidnight)
	}
}

func TestDayStartCutsAtTheFirstInstantOfTheNewDay(t *testing.T) {
	zone := time.FixedZone("UTC+2", 2*60*60)
	firstInstant := time.Date(2026, time.December, 16, 0, 0, 0, 1, zone)
	want := time.Date(2026, time.December, 16, 0, 0, 0, 0, zone)
	if got := DayStart(firstInstant); !got.Equal(want) {
		t.Fatalf("DayStart(00:00:00.000000001) = %v, want %v", got, want)
	}
}
