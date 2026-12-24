package host

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestSessionPickRefusesAnotherSessionsApproval(t *testing.T) {
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	p := newTestPendingApproval("alpha")
	release := registerTestApproval(t, approvalTab, p)
	defer release()

	cmd := sessionLeafFor(verbPick, sessionPickLeaf(testSessionLeafNames(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab))
	_, err := cmd.Run(context.Background(), contracts.Input{Args: map[string]string{paramName: "beta", "value": approvalPickPrefix + p.id + ":allow"}})
	if !errors.Is(err, errApprovalNotOwned) {
		t.Fatalf("err = %v, want errApprovalNotOwned", err)
	}
	assertSettlement(t, p, false)
}

func TestHubPickRefusesAnotherSessionsApprovalEvenWhenItsDriverAccepts(t *testing.T) {
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	beta := &sessionDriver{name: "beta", queue: newInputQueue(1), enqueueTimeout: time.Second}
	sessionTab.register("beta", beta)
	p := newTestPendingApproval("alpha")
	release := registerTestApproval(t, approvalTab, p)
	defer release()

	h := &hub{approvals: approvalTab, sessions: sessionTab}
	if h.Pick("beta", approvalPickPrefix+p.id+":allow") {
		t.Fatal("hub.Pick accepted another session's approval")
	}
	if beta.queue.pending() != 0 {
		t.Fatal("another session's approval reached that session's driver")
	}
	assertSettlement(t, p, false)
}
