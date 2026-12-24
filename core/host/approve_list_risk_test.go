//go:build !windows

package host

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
)

type listedApprovalRow struct {
	ID       string    `json:"id"`
	Deadline time.Time `json:"deadline"`
	Risk     *string   `json:"risk"`
}

func listedApprovalRows(t *testing.T, listed string) []listedApprovalRow {
	t.Helper()
	var rows []listedApprovalRow
	if err := json.Unmarshal([]byte(listed), &rows); err != nil {
		t.Fatalf("approve list --json = %s: %v", listed, err)
	}
	return rows
}

func listPendingApprovalsJSON(t *testing.T, approvals *approvalTable, sessions *sessionTable) string {
	t.Helper()
	listed, err := renderApprovalListing(i18n.English, pendingApprovals(approvals, sessions), true)
	if err != nil {
		t.Fatal(err)
	}
	return listed
}

func pendingDeadline(approvals *approvalTable, id string) time.Time {
	approvals.mu.Lock()
	defer approvals.mu.Unlock()
	return approvals.m[id].deadline.UTC().Truncate(time.Second)
}

func gatewayText(events []contracts.Event, kind, approvalID string) (string, bool) {
	for i := range events {
		if events[i].T == kind && events[i].Value == approvalID {
			return events[i].Text, true
		}
	}
	return "", false
}

func parseGatewayInstant(t *testing.T, text string) time.Time {
	t.Helper()
	instant, err := time.Parse(time.RFC3339, text)
	if err != nil {
		t.Fatalf("the gateway deadline %q is not RFC 3339: %v", text, err)
	}
	return instant
}

func TestApproveListJSONCarriesTheDeadlineAndRiskOfEachPendingApproval(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	sessions.register("s1", newApprovalStreamDriver(func(string, contracts.Event) {}))
	req := approval.Request{Tool: "Bash", Subject: "make test"}
	sessions.setVerdict("s1", req, approval.RiskHigh)
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard)
	approvals.warn = &bytes.Buffer{}
	out := askInBackground(approvals, sessions, "s1", req, askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)

	rows := listedApprovalRows(t, listPendingApprovalsJSON(t, approvals, sessions))
	if len(rows) != 1 || rows[0].ID != pending.ID {
		t.Fatalf("approve list rows = %+v, want the one pending approval %s", rows, pending.ID)
	}
	if want := pendingDeadline(approvals, pending.ID); !rows[0].Deadline.Equal(want) {
		t.Fatalf("approve list deadline = %s, want the absolute instant %s", rows[0].Deadline, want)
	}
	if rows[0].Risk == nil || *rows[0].Risk != approval.RiskHigh.String() {
		t.Fatalf("approve list risk = %v, want %q", rows[0].Risk, approval.RiskHigh.String())
	}

	mustAnswerApprovalPick(t, approvals, "s1", approvalPickPrefix+pending.ID+":deny")
	awaitAsk(t, out)
}

func TestApproveListJSONCarriesAnUnknownRiskAsNull(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	sessions.register("s1", newApprovalStreamDriver(func(string, contracts.Event) {}))
	req := approval.Request{Tool: "Bash", Subject: "make test"}
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard)
	approvals.warn = &bytes.Buffer{}
	out := askInBackground(approvals, sessions, "s1", req, askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)

	listed := listPendingApprovalsJSON(t, approvals, sessions)
	if !strings.Contains(listed, `"risk":null`) {
		t.Fatalf("approve list --json = %s, want the unknown risk as null", listed)
	}
	rows := listedApprovalRows(t, listed)
	if len(rows) != 1 || rows[0].ID != pending.ID || rows[0].Risk != nil {
		t.Fatalf("approve list rows = %+v, want the one pending approval %s with no risk", rows, pending.ID)
	}
	if want := pendingDeadline(approvals, pending.ID); !rows[0].Deadline.Equal(want) {
		t.Fatalf("approve list deadline = %s, want the absolute instant %s", rows[0].Deadline, want)
	}

	mustAnswerApprovalPick(t, approvals, "s1", approvalPickPrefix+pending.ID+":deny")
	awaitAsk(t, out)
}

func TestApproveListShowsTheSameDeadlineAndRiskAsTheGateway(t *testing.T) {
	gw := &eventGateway{menuGatewayFake: &menuGatewayFake{}}
	driver := &sessionDriver{messages: clitext.NewMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", operator: fixedLanguageSource(i18n.English), gateways: []contracts.GatewaySet{{Gateway: gw, Reader: gw}}}
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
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

	rows := listedApprovalRows(t, listPendingApprovalsJSON(t, approvals, sessions))
	if len(rows) != 1 {
		t.Fatalf("approve list rows = %+v, want one", rows)
	}
	if want := parseGatewayInstant(t, gatewayDeadline); !rows[0].Deadline.Equal(want) {
		t.Fatalf("approve list deadline = %s, the gateway received %q", rows[0].Deadline, gatewayDeadline)
	}
	if rows[0].Risk == nil || *rows[0].Risk != gatewayRisk {
		t.Fatalf("approve list risk = %v, the gateway received %q", rows[0].Risk, gatewayRisk)
	}

	mustAnswerApprovalPick(t, approvals, "s1", approvalPickPrefix+pending.ID+":deny")
	awaitAsk(t, out)
}

func TestApproveListShowsTheAccessQuestionDeadlineAsTheGateway(t *testing.T) {
	fx := isolateTokenTest(t)
	if _, err := addWithToken(t, fx, "testbackend:work", tokenSentinel+"\n"); err != nil {
		t.Fatal(err)
	}
	zone := time.FixedZone("UTC+2", 2*60*60)
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	sessions := accessTestSessions(&clock)
	var tapped []contracts.Event
	driver := &sessionDriver{messages: clitext.NewMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", operator: fixedLanguageSource(i18n.English), emitTap: func(event contracts.Event) { tapped = append(tapped, event) }}
	question := &accessQuestion{id: "q1", connection: "testbackend:work", person: "ana", level: accessLevel, session: "s1", asked: clock, expires: clock.Add(accessQuestionTTL).In(zone)}
	if !sessions.access.open(question) {
		t.Fatal("the access question was not opened")
	}
	driver.askAccess(context.Background(), question)
	gatewayDeadline, ok := gatewayText(tapped, eventwire.EventApproval, question.id)
	if !ok {
		t.Fatal("the gateway was not sent the access question deadline")
	}
	if !strings.HasSuffix(gatewayDeadline, "Z") {
		t.Fatalf("the gateway deadline %q is not in UTC", gatewayDeadline)
	}

	pending := accessPendingEntries(WithLocalOperator(context.Background()), fx.store, sessions, clock)
	listed, err := renderApprovalListing(i18n.English, pending, true)
	if err != nil {
		t.Fatal(err)
	}
	rows := listedApprovalRows(t, listed)
	if len(rows) != 1 || rows[0].ID != question.id {
		t.Fatalf("approve list rows = %+v, want the one access question %s", rows, question.id)
	}
	if want := parseGatewayInstant(t, gatewayDeadline); !rows[0].Deadline.Equal(want) {
		t.Fatalf("approve list deadline = %s, the gateway received %q", rows[0].Deadline, gatewayDeadline)
	}
	if rows[0].Risk != nil {
		t.Fatalf("approve list risk = %v, want none for an access question", *rows[0].Risk)
	}
}

func TestApproveListStatesTheDeadlineInUTCWhateverTheZone(t *testing.T) {
	zone := time.FixedZone("UTC+2", 2*60*60)
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard)
	approvals.warn = &bytes.Buffer{}
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	pending := newTestPendingApproval("s1")
	pending.deadline = time.Date(2026, 12, 21, 12, 0, 0, 0, zone)
	release := registerTestApproval(t, approvals, pending)
	defer release()

	if listed := listPendingApprovalsJSON(t, approvals, sessions); !strings.Contains(listed, `"deadline":"2026-12-21T10:00:00Z"`) {
		t.Fatalf("approve list --json = %s, want the deadline in UTC with the Z suffix", listed)
	}
	listed, err := renderApprovalListing(i18n.French, pendingApprovals(approvals, sessions), false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(listed, "échéance 2026-12-21T10:00:00Z") {
		t.Fatalf("approve list = %q, want the deadline in UTC with the Z suffix", listed)
	}
}

func TestApproveListTextNamesTheDeadlineAndRiskInFrench(t *testing.T) {
	high := approval.RiskHigh
	deadline := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	pending := []PendingApproval{
		{ID: "a1", Session: "s1", Tool: "Bash", Subject: "make test", Age: time.Minute, Deadline: deadline, Risk: &high},
		{ID: "b2", Session: "s2", Tool: "Bash", Subject: "make lint", Age: time.Minute, Deadline: deadline},
	}
	listed, err := renderApprovalListing(i18n.French, pending, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"échéance 2026-12-21T10:00:00Z", "risque élevé", "risque inconnu"} {
		if !strings.Contains(listed, want) {
			t.Fatalf("approve list = %q, want it to contain %q", listed, want)
		}
	}
}

func TestApproveListNamesEveryRiskLevelApartFromUnknown(t *testing.T) {
	msgs := clitext.NewMessages()
	unknown := riskText(msgs, i18n.English, nil)
	seen := make(map[string]approval.Risk)
	for _, risk := range approval.Risks() {
		text := riskText(msgs, i18n.English, &risk)
		if text == unknown {
			t.Fatalf("risk %s is listed as %q, the unknown text", risk, text)
		}
		if other, dup := seen[text]; dup {
			t.Fatalf("risks %s and %s are both listed as %q", other, risk, text)
		}
		seen[text] = risk
	}
}

func renderApprovalListing(lang i18n.Language, pending []PendingApproval, asJSON bool) (string, error) {
	return cli.Render(clitext.NewMessages(), contracts.DataResult(approvalListing(pending)), nil, asJSON, lang)
}
