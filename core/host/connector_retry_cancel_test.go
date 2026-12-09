//go:build !windows

package host

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

func TestACancelledRetryIsNotLoggedAsAWithdrawalFailure(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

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
