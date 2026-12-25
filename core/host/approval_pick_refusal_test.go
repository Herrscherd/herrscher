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

func TestApprovalPickRefusesAnExpiredApproval(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	var elapsed time.Duration
	approvalTab := testApprovals(t, servedTo(sessionTab), func(needs *approvaldesk.Needs) {
		needs.Now = func() time.Time { return time.Now().Add(elapsed) }
	})
	alpha := delivering(&sessionDriver{audience: followedBy(), messages: clitext.NewMessages(), name: "alpha", queue: testQueue(1), enqueueTimeout: time.Second})
	sessionTab.register("alpha", alpha)
	p := askAndWait(t, approvalTab, "alpha", approval.Request{Tool: "Bash"})
	elapsed = 2 * time.Hour
	value := approvalview.Pick(p.id, approvaldesk.Once)

	cmd := sessionLeafFor(verbPick, sessionPickLeaf(testSessionLeafNames(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab))
	_, err := cmd.Run(context.Background(), contracts.Input{Args: map[string]string{paramName: "alpha", "value": value}})
	if noticeCode(err) != contracts.CodeRequestNotWaiting {
		t.Fatalf("sessionPickVerb err = %v, want a CodeRequestNotWaiting refusal", err)
	}
	assertSettlement(t, p, false)

	h := &hub{approvals: approvalTab, sessions: sessionTab}
	if h.Pick("alpha", value) {
		t.Fatal("hub.Pick accepted an approval past its deadline")
	}
	if alpha.queue.Len() != 0 {
		t.Fatal("an expired approval's pick reached the session's driver")
	}
	assertSettlement(t, p, false)
}

func TestApprovalPickRefusesAnUnknownApproval(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	alpha := delivering(&sessionDriver{audience: followedBy(), messages: clitext.NewMessages(), name: "alpha", queue: testQueue(1), enqueueTimeout: time.Second})
	sessionTab.register("alpha", alpha)
	value := approvalview.Pick("unknown-approval", approvaldesk.Once)

	cmd := sessionLeafFor(verbPick, sessionPickLeaf(testSessionLeafNames(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab))
	_, err := cmd.Run(context.Background(), contracts.Input{Args: map[string]string{paramName: "alpha", "value": value}})
	if noticeCode(err) != contracts.CodeRequestNotWaiting {
		t.Fatalf("sessionPickVerb err = %v, want a CodeRequestNotWaiting refusal", err)
	}

	h := &hub{approvals: approvalTab, sessions: sessionTab}
	if h.Pick("alpha", value) {
		t.Fatal("hub.Pick accepted an unknown approval")
	}
	if alpha.queue.Len() != 0 {
		t.Fatal("an unknown approval's pick reached the session's driver")
	}
}
