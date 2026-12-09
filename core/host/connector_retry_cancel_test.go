//go:build !windows

package host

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
	var retained retainedWithdrawals
	retained.keep(noticeKey{instance: "alpha", id: "notice-1"}, func(context.Context) bool {
		cancel()
		return false
	})
	retained.retryAll(ctx)

	if strings.Contains(logs.String(), "still visible") {
		t.Fatalf("a shutdown cancelling the retry is logged as a failure: %s", logs.String())
	}
}

func TestACancelledDropOfARemovedInstanceIsNotLoggedAsAWithdrawalFailure(t *testing.T) {
	logs := captureDefaultLogs(t)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var retained retainedWithdrawals
	retained.keep(noticeKey{instance: "alpha", id: "notice-1"}, func(context.Context) bool {
		cancel()
		return false
	})
	retained.dropInstance(ctx, "alpha")

	if strings.Contains(logs.String(), "still visible") {
		t.Fatalf("a shutdown cancelling the drop of a removed instance is logged as a failure: %s", logs.String())
	}
}

func TestAFailedDropOfARemovedInstanceIsLogged(t *testing.T) {
	logs := captureDefaultLogs(t)

	var retained retainedWithdrawals
	retained.keep(noticeKey{instance: "alpha", id: "notice-1"}, func(context.Context) bool {
		return false
	})
	retained.dropInstance(t.Context(), "alpha")

	if !strings.Contains(logs.String(), "still visible") {
		t.Fatalf("a real withdrawal failure at a removed instance is not logged: %q", logs.String())
	}
}
