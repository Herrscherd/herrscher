package connectors

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

func captureDefaultLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &logs
}

func TestACancelledRetryIsNotLoggedAsAWithdrawalFailure(t *testing.T) {
	logs := captureDefaultLogs(t)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reminders := NewReminders()
	reminders.Retain(ReminderKey{Instance: "alpha", NoticeID: "notice-1"}, func(context.Context) bool {
		cancel()
		return false
	})
	reminders.Retry(ctx)

	if strings.Contains(logs.String(), "still visible") {
		t.Fatalf("a shutdown cancelling the retry is logged as a failure: %s", logs.String())
	}
}

func TestACancelledDropOfARemovedInstanceIsNotLoggedAsAWithdrawalFailure(t *testing.T) {
	logs := captureDefaultLogs(t)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reminders := NewReminders()
	reminders.Retain(ReminderKey{Instance: "alpha", NoticeID: "notice-1"}, func(context.Context) bool {
		cancel()
		return false
	})
	reminders.Forget(ctx, "alpha")

	if strings.Contains(logs.String(), "still visible") {
		t.Fatalf("a shutdown cancelling the drop of a removed instance is logged as a failure: %s", logs.String())
	}
}

func TestAFailedDropOfARemovedInstanceIsLogged(t *testing.T) {
	logs := captureDefaultLogs(t)

	reminders := NewReminders()
	reminders.Retain(ReminderKey{Instance: "alpha", NoticeID: "notice-1"}, func(context.Context) bool {
		return false
	})
	reminders.Forget(t.Context(), "alpha")

	if !strings.Contains(logs.String(), "still visible") {
		t.Fatalf("a real withdrawal failure at a removed instance is not logged: %q", logs.String())
	}
}

func TestARetryUnderACancelledContextNeitherCallsTheNoticeBoardNorCounts(t *testing.T) {
	reminders := NewReminders()
	calls := 0
	reminders.Retain(ReminderKey{Instance: "alpha", NoticeID: "notice-1"}, func(context.Context) bool {
		calls++
		return false
	})
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	reminders.Retry(cancelled)
	if calls != 0 {
		t.Fatalf("a retry under a cancelled context called the notice board %d times, want 0", calls)
	}
	wantStuckAtTheThirdRefusal(t, reminders)
}

func TestARefusalGivenWhileTheContextIsCancelledIsNotCounted(t *testing.T) {
	reminders := NewReminders()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reminders.Retain(ReminderKey{Instance: "alpha", NoticeID: "notice-1"}, func(context.Context) bool {
		cancel()
		return false
	})
	if stuck := reminders.Retry(ctx); len(stuck) != 0 {
		t.Fatalf("a refusal given during shutdown reports %v stuck", stuck)
	}
	wantStuckAtTheThirdRefusal(t, reminders)
}

func wantStuckAtTheThirdRefusal(t *testing.T, reminders *Reminders) {
	t.Helper()
	if stuck := reminders.Retry(t.Context()); len(stuck) != 0 {
		t.Fatalf("second refusal: %v reported stuck, want the cancelled one not counted", stuck)
	}
	if stuck := reminders.Retry(t.Context()); len(stuck) != 1 || stuck[0] != "alpha" {
		t.Fatalf("third refusal: stuck = %v, want alpha", stuck)
	}
	if stuck := reminders.Retry(t.Context()); len(stuck) != 0 {
		t.Fatalf("fourth refusal: %v reported stuck again, want one warning only", stuck)
	}
}
