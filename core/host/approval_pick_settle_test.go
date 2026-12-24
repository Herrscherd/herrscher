package host

import (
	"context"
	"io"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestSessionPickReportsAnApprovalAlreadySettled(t *testing.T) {
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	p := newTestPendingApproval("alpha")
	release := registerTestApproval(t, approvalTab, p)
	defer release()
	mustAnswerApprovalPick(t, approvalTab, "alpha", approvalPickPrefix+p.id+":deny")

	cmd := sessionLeafFor(verbPick, sessionPickLeaf(testSessionLeafNames(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab))
	_, err := cmd.Run(context.Background(), contracts.Input{Args: map[string]string{paramName: "alpha", "value": approvalPickPrefix + p.id + ":allow"}})
	if noticeCode(err) != contracts.CodeRequestNotWaiting {
		t.Fatalf("err = %v, want a CodeRequestNotWaiting refusal", err)
	}
}

func TestHubPickRefusesAnApprovalAlreadySettled(t *testing.T) {
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	alpha := &sessionDriver{name: "alpha", queue: newInputQueue(1), enqueueTimeout: time.Second}
	sessionTab.register("alpha", alpha)
	p := newTestPendingApproval("alpha")
	release := registerTestApproval(t, approvalTab, p)
	defer release()
	mustAnswerApprovalPick(t, approvalTab, "alpha", approvalPickPrefix+p.id+":deny")

	h := &hub{approvals: approvalTab, sessions: sessionTab}
	if h.Pick("alpha", approvalPickPrefix+p.id+":allow") {
		t.Fatal("hub.Pick accepted an approval already settled")
	}
	if alpha.queue.pending() != 0 {
		t.Fatal("a settled approval's pick reached the session's driver")
	}
}

func TestHubPickRefusesAMalformedApprovalPick(t *testing.T) {
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	alpha := &sessionDriver{name: "alpha", queue: newInputQueue(1), enqueueTimeout: time.Second}
	sessionTab.register("alpha", alpha)
	p := newTestPendingApproval("alpha")
	release := registerTestApproval(t, approvalTab, p)
	defer release()

	h := &hub{approvals: approvalTab, sessions: sessionTab}
	for _, value := range []string{approvalPickPrefix + p.id, approvalPickPrefix + p.id + ":bogus"} {
		if h.Pick("alpha", value) {
			t.Fatalf("value %q: hub.Pick accepted a malformed approval pick", value)
		}
		if alpha.queue.pending() != 0 {
			t.Fatalf("value %q: a malformed approval pick reached the session's driver", value)
		}
		assertSettlement(t, p, false)
	}
}
