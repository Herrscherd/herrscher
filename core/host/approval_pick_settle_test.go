package host

import (
	"context"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
)

func TestSessionPickReportsAnApprovalAlreadySettled(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	p := askAndWait(t, approvalTab, "alpha", approval.Request{Tool: "Bash"})
	mustAnswerApprovalPick(t, approvalTab, "alpha", approvalview.Pick(p.id, approvaldesk.Refused))

	cmd := sessionLeafFor(verbPick, sessionPickLeaf(testSessionLeafNames(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab))
	_, err := cmd.Run(context.Background(), contracts.Input{Args: map[string]string{paramName: "alpha", "value": approvalview.Pick(p.id, approvaldesk.Once)}})
	if noticeCode(err) != contracts.CodeRequestNotWaiting {
		t.Fatalf("err = %v, want a CodeRequestNotWaiting refusal", err)
	}
}

func TestHubPickRefusesAnApprovalAlreadySettled(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	alpha := delivering(&sessionDriver{audience: followedBy(), messages: clitext.NewMessages(), name: "alpha", queue: testQueue(1), enqueueTimeout: time.Second})
	sessionTab.register("alpha", alpha)
	p := askAndWait(t, approvalTab, "alpha", approval.Request{Tool: "Bash"})
	mustAnswerApprovalPick(t, approvalTab, "alpha", approvalview.Pick(p.id, approvaldesk.Refused))

	h := &hub{approvals: approvalTab, sessions: sessionTab}
	if h.Pick("alpha", approvalview.Pick(p.id, approvaldesk.Once)) {
		t.Fatal("hub.Pick accepted an approval already settled")
	}
	if alpha.queue.Len() != 0 {
		t.Fatal("a settled approval's pick reached the session's driver")
	}
}

func TestHubPickRefusesAMalformedApprovalPick(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	alpha := delivering(&sessionDriver{audience: followedBy(), messages: clitext.NewMessages(), name: "alpha", queue: testQueue(1), enqueueTimeout: time.Second})
	sessionTab.register("alpha", alpha)
	p := askAndWait(t, approvalTab, "alpha", approval.Request{Tool: "Bash"})

	h := &hub{approvals: approvalTab, sessions: sessionTab}
	for _, value := range malformedPicks(p.id) {
		if h.Pick("alpha", value) {
			t.Fatalf("value %q: hub.Pick accepted a malformed approval pick", value)
		}
		if alpha.queue.Len() != 0 {
			t.Fatalf("value %q: a malformed approval pick reached the session's driver", value)
		}
		assertSettlement(t, p, false)
	}
}
