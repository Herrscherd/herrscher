package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
)

func TestSessionPickRefusesAnotherSessionsApproval(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	p := askAndWait(t, approvalTab, "alpha", approval.Request{Tool: "Bash"})

	cmd := sessionLeafFor(verbPick, sessionPickLeaf(testSessionLeafNames(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab))
	_, err := cmd.Run(context.Background(), contracts.Input{Args: map[string]string{paramName: "beta", "value": approvalview.Pick(p.id, approvaldesk.Once)}})
	if !errors.Is(err, approvalview.ErrPickNotOwned) {
		t.Fatalf("err = %v, want approvalview.ErrPickNotOwned", err)
	}
	assertSettlement(t, p, false)
}

func TestHubPickRefusesAnotherSessionsApprovalEvenWhenItsDriverAccepts(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	beta := delivering(&sessionDriver{audience: followedBy(), messages: clitext.NewMessages(), name: "beta", queue: testQueue(1), enqueueTimeout: time.Second})
	sessionTab.register("beta", beta)
	p := askAndWait(t, approvalTab, "alpha", approval.Request{Tool: "Bash"})

	h := &hub{approvals: approvalTab, sessions: sessionTab}
	if h.Pick("beta", approvalview.Pick(p.id, approvaldesk.Once)) {
		t.Fatal("hub.Pick accepted another session's approval")
	}
	if beta.queue.Len() != 0 {
		t.Fatal("another session's approval reached that session's driver")
	}
	assertSettlement(t, p, false)
}
