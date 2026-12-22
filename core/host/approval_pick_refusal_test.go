package host

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestApprovalPickRefusesAnExpiredApproval(t *testing.T) {
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	alpha := &sessionDriver{name: "alpha", queue: newInputQueue(1), enqueueTimeout: time.Second}
	sessionTab.register("alpha", alpha)
	p := newTestPendingApproval("alpha")
	p.deadline = time.Now().Add(-time.Second)
	release := registerTestApproval(t, approvalTab, p)
	defer release()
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
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	alpha := &sessionDriver{name: "alpha", queue: newInputQueue(1), enqueueTimeout: time.Second}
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
	err := requestNotWaitingRefusal(newHostMessages(), "abc")
	french := NewMessages().Localize(clitext.NewMessages(), i18n.French, err).Error()
	if !strings.Contains(french, "aucune demande « abc » n'attend de réponse") {
		t.Fatalf("French text = %q, want the French catalogue wording", french)
	}
	english := NewMessages().Localize(clitext.NewMessages(), i18n.English, err).Error()
	if !strings.Contains(english, "no request \"abc\" is waiting") {
		t.Fatalf("English text = %q", english)
	}
}
