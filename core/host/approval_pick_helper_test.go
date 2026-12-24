package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

func mustAnswerApprovalPick(t *testing.T, approvals *approvaldesk.Desk, session, value string) {
	t.Helper()
	if _, err := answerApprovalPick(clitext.NewMessages(), approvals, session, value); err != nil {
		t.Fatal(err)
	}
}
