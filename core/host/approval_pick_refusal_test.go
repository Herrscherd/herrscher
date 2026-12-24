package host

import (
	"context"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
)

func TestApprovalPickRefusesAnExpiredApproval(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	var elapsed time.Duration
	approvalTab := testApprovals(t, servedTo(sessionTab), func(needs *approvaldesk.Needs) {
		needs.Now = func() time.Time { return time.Now().Add(elapsed) }
	})
	alpha := &sessionDriver{messages: clitext.NewMessages(), name: "alpha", queue: newInputQueue(1), enqueueTimeout: time.Second}
	sessionTab.register("alpha", alpha)
	p := askAndWait(t, approvalTab, "alpha", approval.Request{Tool: "Bash"})
	elapsed = 2 * time.Hour
	value := approvalPickPrefix + p.id + ":allow"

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
	if alpha.queue.pending() != 0 {
		t.Fatal("an expired approval's pick reached the session's driver")
	}
	assertSettlement(t, p, false)
}

func TestApprovalPickRefusesAnUnknownApproval(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	alpha := &sessionDriver{messages: clitext.NewMessages(), name: "alpha", queue: newInputQueue(1), enqueueTimeout: time.Second}
	sessionTab.register("alpha", alpha)
	value := approvalPickPrefix + "unknown-approval:allow"

	cmd := sessionLeafFor(verbPick, sessionPickLeaf(testSessionLeafNames(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab))
	_, err := cmd.Run(context.Background(), contracts.Input{Args: map[string]string{paramName: "alpha", "value": value}})
	if noticeCode(err) != contracts.CodeRequestNotWaiting {
		t.Fatalf("sessionPickVerb err = %v, want a CodeRequestNotWaiting refusal", err)
	}

	h := &hub{approvals: approvalTab, sessions: sessionTab}
	if h.Pick("alpha", value) {
		t.Fatal("hub.Pick accepted an unknown approval")
	}
	if alpha.queue.pending() != 0 {
		t.Fatal("an unknown approval's pick reached the session's driver")
	}
}

func TestRequestNotWaitingIsLocalizedAtTheSource(t *testing.T) {
	err := approvecmd.NotWaiting(clitext.NewMessages(), "abc")
	french := LocalizeError(clitext.NewMessages(), i18n.French, err).Error()
	if !strings.Contains(french, "aucune demande « abc » n'attend de réponse") {
		t.Fatalf("French text = %q, want the French catalogue wording", french)
	}
	english := LocalizeError(clitext.NewMessages(), i18n.English, err).Error()
	if !strings.Contains(english, "no request \"abc\" is waiting") {
		t.Fatalf("English text = %q", english)
	}
}
