//go:build !windows

package host

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
)

type listedApprovalRow struct {
	ID       string `json:"id"`
	Deadline string `json:"deadline"`
	Risk     string `json:"risk"`
}

func listedApprovalRows(t *testing.T, approvals *approvalTable, sessions *sessionTable) []listedApprovalRow {
	t.Helper()
	listed, err := listApprovals(clitext.NewMessages(), i18n.English, pendingApprovals(approvals, sessions), true)
	if err != nil {
		t.Fatal(err)
	}
	var rows []listedApprovalRow
	if err := json.Unmarshal([]byte(listed), &rows); err != nil {
		t.Fatalf("approve list --json = %s: %v", listed, err)
	}
	return rows
}

func pendingDeadline(approvals *approvalTable, id string) string {
	approvals.mu.Lock()
	defer approvals.mu.Unlock()
	return approvals.m[id].deadline.UTC().Format(time.RFC3339)
}

func gatewayText(events []contracts.Event, kind, approvalID string) (string, bool) {
	for i := range events {
		if events[i].T == kind && events[i].Value == approvalID {
			return events[i].Text, true
		}
	}
	return "", false
}

func TestApproveListJSONCarriesTheDeadlineAndRiskOfEachPendingApproval(t *testing.T) {
	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	sessions.register("s1", newApprovalStreamDriver(func(string, contracts.Event) {}))
	req := approval.Request{Tool: "Bash", Subject: "make test"}
	sessions.setVerdict("s1", req, approval.RiskHigh)
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard)
	approvals.warn = &bytes.Buffer{}
	out := askInBackground(approvals, sessions, "s1", req, askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)

	rows := listedApprovalRows(t, approvals, sessions)
	if len(rows) != 1 || rows[0].ID != pending.ID {
		t.Fatalf("approve list rows = %+v, want the one pending approval %s", rows, pending.ID)
	}
	if want := pendingDeadline(approvals, pending.ID); rows[0].Deadline != want {
		t.Fatalf("approve list deadline = %q, want the absolute RFC 3339 instant %q", rows[0].Deadline, want)
	}
	if rows[0].Risk != approval.RiskHigh.String() {
		t.Fatalf("approve list risk = %q, want %q", rows[0].Risk, approval.RiskHigh.String())
	}

	mustAnswerApprovalPick(t, approvals, "s1", approvalPickPrefix+pending.ID+":deny")
	awaitAsk(t, out)
}

func TestApproveListShowsTheSameDeadlineAndRiskAsTheGateway(t *testing.T) {
	gw := &eventGateway{menuGatewayFake: &menuGatewayFake{}}
	driver := &sessionDriver{messages: newHostMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", operator: fixedLanguageSource(i18n.English), gateways: []contracts.GatewaySet{{Gateway: gw, Reader: gw}}}
	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	sessions.register("s1", driver)
	req := approval.Request{Tool: "Bash", Subject: "make test"}
	sessions.setVerdict("s1", req, approval.RiskMedium)
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard)
	approvals.warn = &bytes.Buffer{}
	out := askInBackground(approvals, sessions, "s1", req, askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)

	var gatewayDeadline, gatewayRisk string
	awaitSignal(t, pollEvery(t, time.Millisecond), "the gateway hears the approval and its risk", func() bool {
		gw.mu.Lock()
		defer gw.mu.Unlock()
		var deadlineHeard, riskHeard bool
		gatewayDeadline, deadlineHeard = gatewayText(gw.emitted, eventwire.EventApproval, pending.ID)
		gatewayRisk, riskHeard = gatewayText(gw.emitted, eventwire.EventApprovalRisk, pending.ID)
		return deadlineHeard && riskHeard
	})

	rows := listedApprovalRows(t, approvals, sessions)
	if len(rows) != 1 {
		t.Fatalf("approve list rows = %+v, want one", rows)
	}
	if rows[0].Deadline != gatewayDeadline {
		t.Fatalf("approve list deadline = %q, the gateway received %q", rows[0].Deadline, gatewayDeadline)
	}
	if rows[0].Risk != gatewayRisk {
		t.Fatalf("approve list risk = %q, the gateway received %q", rows[0].Risk, gatewayRisk)
	}

	mustAnswerApprovalPick(t, approvals, "s1", approvalPickPrefix+pending.ID+":deny")
	awaitAsk(t, out)
}

func TestApproveListTextNamesTheDeadlineAndRiskInFrench(t *testing.T) {
	pending := []PendingApproval{
		{ID: "a1", Session: "s1", Tool: "Bash", Subject: "make test", Age: time.Minute, Deadline: "2026-12-21T10:00:00Z", Risk: approval.RiskHigh},
		{ID: "b2", Session: "s2", Tool: "Bash", Subject: "make lint", Age: time.Minute},
	}
	listed, err := listApprovals(clitext.NewMessages(), i18n.French, pending, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"échéance 2026-12-21T10:00:00Z", "risque élevé", "sans échéance", "risque inconnu"} {
		if !strings.Contains(listed, want) {
			t.Fatalf("approve list = %q, want it to contain %q", listed, want)
		}
	}
}
