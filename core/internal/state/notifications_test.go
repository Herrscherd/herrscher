package state

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

var errTestRefused = errors.New("refused")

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

func TestNotificationSettingsSurviveAReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	want := Notifications{Quiet: QuietHours{From: clockAt(t, "22:00"), To: clockAt(t, "07:30"), Set: true}, Remind: 90 * time.Second}
	if _, err = st.ChangeNotifications(func(Notifications) (Notifications, error) { return want, nil }); err != nil {
		t.Fatalf("ChangeNotifications: %v", err)
	}
	reloaded, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState after the change: %v", err)
	}
	if got := reloaded.Notifications(); got != want {
		t.Fatalf("after a reload the settings are %+v, want %+v", got, want)
	}
}

func TestApprovalRemindDefaultsToTwoMinutesAndZeroTurnsItOff(t *testing.T) {
	st, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if got := st.Notifications().Remind; got != DefaultApprovalRemind {
		t.Fatalf("the reminder defaults to %v, want %v", got, DefaultApprovalRemind)
	}
	if _, err := st.ChangeNotifications(func(current Notifications) (Notifications, error) {
		current.Remind = 0
		return current, nil
	}); err != nil {
		t.Fatalf("ChangeNotifications: %v", err)
	}
	if got := st.Notifications().Remind; got != 0 {
		t.Fatalf("after 0 the reminder is %v, want off", got)
	}
}

func TestFailedNotificationSaveLeavesTheSettingsAsTheyWere(t *testing.T) {
	st, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	before := st.Notifications()
	if _, err := st.ChangeNotifications(func(current Notifications) (Notifications, error) {
		return current, errTestRefused
	}); err == nil {
		t.Fatal("a refused change reported no error")
	}
	if got := st.Notifications(); got != before {
		t.Fatalf("a refused change moved the settings to %+v", got)
	}
}

func TestAHandEditedReminderOutsideTheRuleReadsAsTheDefault(t *testing.T) {
	st, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if _, err := st.ChangeNotifications(func(current Notifications) (Notifications, error) {
		current.Remind = 5 * time.Second
		return current, nil
	}); err != nil {
		t.Fatalf("ChangeNotifications: %v", err)
	}
	if got := st.Notifications().Remind; got != DefaultApprovalRemind {
		t.Fatalf("a reminder of 5s, under the minimum, reads as %v, want the default %v", got, DefaultApprovalRemind)
	}
}
