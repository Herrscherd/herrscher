//go:build !windows

package host

import (
	"context"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
)

func pendingDeadline(approvals *approvaldesk.Desk, id string) time.Time {
	waiting, _ := approvals.Find(id)
	return waiting.Deadline.UTC().Truncate(time.Second)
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
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	sessions.register("s1", newApprovalStreamDriver(func(string, contracts.Event) {}))
	req := approval.Request{Tool: "Bash", Subject: "make test"}
	approvalSessions{sessions: sessions}.RecordRisk("s1", req, approval.RiskHigh)
	approvals := testApprovals(t, servedTo(sessions))
	out := askInBackground(approvals, "s1", req, askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)

	rows := listedApprovals(WithLocalOperator(t.Context()), t, pendingList(t, approvals, sessions))
	if len(rows) != 1 || rows[0].ID != pending.ID {
		t.Fatalf("approve list rows = %+v, want the one pending approval %s", rows, pending.ID)
	}
	if want := pendingDeadline(approvals, pending.ID); !rows[0].Deadline.Equal(want) {
		t.Fatalf("approve list deadline = %s, want the absolute instant %s", rows[0].Deadline, want)
	}
	if rows[0].Risk == nil || *rows[0].Risk != approval.RiskHigh.String() {
		t.Fatalf("approve list risk = %v, want %q", rows[0].Risk, approval.RiskHigh.String())
	}

	mustAnswerApprovalPick(t, approvals, "s1", approvalview.Pick(pending.ID, approvaldesk.Refused))
	awaitAsk(t, out)
}

func TestApproveListShowsTheSameDeadlineAndRiskAsTheGateway(t *testing.T) {
	gw := &eventGateway{menuGatewayFake: &menuGatewayFake{}}
	driver := delivering(&sessionDriver{messages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", operator: fixedLanguageSource(i18n.English), audience: followedBy(contracts.GatewaySet{Gateway: gw, Reader: gw})})
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	sessions.register("s1", driver)
	req := approval.Request{Tool: "Bash", Subject: "make test"}
	approvalSessions{sessions: sessions}.RecordRisk("s1", req, approval.RiskMedium)
	approvals := testApprovals(t, servedTo(sessions))
	out := askInBackground(approvals, "s1", req, askPolicy(), approval.ModeAsk, time.Minute)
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

	rows := listedApprovals(WithLocalOperator(t.Context()), t, pendingList(t, approvals, sessions))
	if len(rows) != 1 {
		t.Fatalf("approve list rows = %+v, want one", rows)
	}
	if want := parseGatewayInstant(t, gatewayDeadline); !rows[0].Deadline.Equal(want) {
		t.Fatalf("approve list deadline = %s, the gateway received %q", rows[0].Deadline, gatewayDeadline)
	}
	if rows[0].Risk == nil || *rows[0].Risk != gatewayRisk {
		t.Fatalf("approve list risk = %v, the gateway received %q", rows[0].Risk, gatewayRisk)
	}

	mustAnswerApprovalPick(t, approvals, "s1", approvalview.Pick(pending.ID, approvaldesk.Refused))
	awaitAsk(t, out)
}

func TestApproveListShowsTheAccessQuestionDeadlineAsTheGateway(t *testing.T) {
	fx := isolateTokenTest(t)
	fx.declareWithToken(t, "testbackend:work")
	zone := time.FixedZone("UTC+2", 2*60*60)
	clock := time.Date(2026, 12, 13, 9, 0, 0, 0, zone)
	rig := newAccessRigOver(fx.store, fx.catalog)
	rig.now = clock
	var tapped []contracts.Event
	driver := delivering(&sessionDriver{audience: followedBy(), messages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", operator: fixedLanguageSource(i18n.English), emitTap: func(event contracts.Event) { tapped = append(tapped, event) }})
	question := rig.ask(t, contracts.LevelRead)
	driver.askAccess(context.Background(), question)
	gatewayDeadline, ok := gatewayText(tapped, eventwire.EventApproval, question.ID)
	if !ok {
		t.Fatal("the gateway was not sent the access question deadline")
	}
	if !strings.HasSuffix(gatewayDeadline, "Z") {
		t.Fatalf("the gateway deadline %q is not in UTC", gatewayDeadline)
	}

	rows := listedApprovals(WithLocalOperator(t.Context()), t, approveOver(t, fx.store, testApprovals(t), rig.sessions, rig.access))
	if len(rows) != 1 || rows[0].ID != question.ID {
		t.Fatalf("approve list rows = %+v, want the one access question %s", rows, question.ID)
	}
	if want := parseGatewayInstant(t, gatewayDeadline); !rows[0].Deadline.Equal(want) {
		t.Fatalf("approve list deadline = %s, the gateway received %q", rows[0].Deadline, gatewayDeadline)
	}
	if rows[0].Risk != nil {
		t.Fatalf("approve list risk = %v, want none for an access question", *rows[0].Risk)
	}
}
