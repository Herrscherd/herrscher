package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
)

func mustAnswerApprovalPick(t *testing.T, approvals *approvaldesk.Desk, session, value string) {
	t.Helper()
	if _, err := approvalview.AnswerPick(clitext.NewMessages(), approvals, session, value, false); err != nil {
		t.Fatal(err)
	}
}
