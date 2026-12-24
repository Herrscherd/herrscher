package state

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

var errTestRefused = errors.New("refused")

func TestNotificationSettingsSurviveAReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	quiet, err := approval.ParseQuietHours("22:00", "07:30")
	if err != nil {
		t.Fatalf("ParseQuietHours: %v", err)
	}
	want := approval.Notifications{Quiet: quiet, Remind: 90 * time.Second}
	if _, err = st.ChangeNotifications(func(approval.Notifications) (approval.Notifications, error) { return want, nil }); err != nil {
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
	if got := st.Notifications().Remind; got != approval.DefaultReminder {
		t.Fatalf("the reminder defaults to %v, want %v", got, approval.DefaultReminder)
	}
	if _, err := st.ChangeNotifications(func(current approval.Notifications) (approval.Notifications, error) {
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
	if _, err := st.ChangeNotifications(func(current approval.Notifications) (approval.Notifications, error) {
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
	if _, err := st.ChangeNotifications(func(current approval.Notifications) (approval.Notifications, error) {
		current.Remind = 5 * time.Second
		return current, nil
	}); err != nil {
		t.Fatalf("ChangeNotifications: %v", err)
	}
	if got := st.Notifications().Remind; got != approval.DefaultReminder {
		t.Fatalf("a reminder of 5s, under the minimum, reads as %v, want the default %v", got, approval.DefaultReminder)
	}
}
