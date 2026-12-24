package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
)

func noticeCode(err error) contracts.Code {
	return contracts.NoticeOf(err).Code
}

func TestSessionPickMalformedAnswerNoticeCarriesItsCode(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	p := askAndWait(t, approvalTab, "alpha", approval.Request{Tool: "Bash"})

	cmd := sessionLeafFor(verbPick, sessionPickLeaf(testSessionLeafNames(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab))
	_, err := cmd.Run(context.Background(), contracts.Input{Args: map[string]string{paramName: "alpha", "value": approvalPickPrefix + p.id + ":bogus"}})
	if got := noticeCode(err); got != contracts.CodeApprovalPickMalformed {
		t.Fatalf("notice code = %v, want %v", got, contracts.CodeApprovalPickMalformed)
	}
	if !errors.Is(err, errApprovalPickMalformed) {
		t.Fatalf("err = %v, want it to wrap errApprovalPickMalformed", err)
	}
	if got := noticeArg(t, contracts.NoticeOf(err), clitext.ParamName); got != "alpha" {
		t.Fatalf("notice %s = %q, want the session", paramName, got)
	}
}

func TestSessionPickAnotherSessionsApprovalNoticeCarriesItsCode(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	p := askAndWait(t, approvalTab, "alpha", approval.Request{Tool: "Bash"})

	cmd := sessionLeafFor(verbPick, sessionPickLeaf(testSessionLeafNames(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab))
	_, err := cmd.Run(context.Background(), contracts.Input{Args: map[string]string{paramName: "beta", "value": approvalPickPrefix + p.id + ":allow"}})
	if got := noticeCode(err); got != contracts.CodeApprovalPickNotOwned {
		t.Fatalf("notice code = %v, want %v", got, contracts.CodeApprovalPickNotOwned)
	}
	if !errors.Is(err, errApprovalNotOwned) {
		t.Fatalf("err = %v, want it to wrap errApprovalNotOwned", err)
	}
	if got := noticeArg(t, contracts.NoticeOf(err), clitext.ParamName); got != "beta" {
		t.Fatalf("notice %s = %q, want the session that asked", paramName, got)
	}
}

func TestApproveAskWithoutTokenNoticeCarriesItsCode(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	sessionTab.issueToken("s1")
	_, err := approveAskWithToken(t, sessionTab, "", "s1")
	if got := noticeCode(err); got != contracts.CodeApproveAskUnauthenticated {
		t.Fatalf("notice code = %v, want %v", got, contracts.CodeApproveAskUnauthenticated)
	}
	if !errors.Is(err, approvecmd.ErrAskUnauthenticated) {
		t.Fatalf("err = %v, want it to wrap approvecmd.ErrAskUnauthenticated", err)
	}
	if got := noticeArg(t, contracts.NoticeOf(err), clitext.ParamName); got != "s1" {
		t.Fatalf("notice %s = %q, want the session", paramName, got)
	}
}
