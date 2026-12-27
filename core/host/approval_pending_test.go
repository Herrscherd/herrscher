package host

import (
	"fmt"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

func awaitPendingLive(t *testing.T, tab *approvaldesk.Desk, want int) []approvaldesk.Waiting {
	t.Helper()
	var pending []approvaldesk.Waiting
	awaitSignal(t, pollEvery(t, time.Millisecond), fmt.Sprintf("%d approvals are pending", want), func() bool {
		pending = tab.Waiting()
		return len(pending) == want
	})
	return pending
}
