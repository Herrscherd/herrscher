package host

import "testing"

func mustAnswerApprovalPick(t *testing.T, approvals *approvalTable, session, value string) {
	t.Helper()
	if _, err := answerApprovalPick(approvals, session, value); err != nil {
		t.Fatal(err)
	}
}
