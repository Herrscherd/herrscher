package host

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

func requireCode(t *testing.T, notice contracts.Notice, code contracts.Code) {
	t.Helper()
	if notice.Code != code {
		t.Fatalf("notice code is %v, want %v", notice.Code, code)
	}
}

func argsOf(notice contracts.Notice) map[string]string {
	args := make(map[string]string, len(notice.Args))
	for _, arg := range notice.Args {
		args[arg.Name()] = fmt.Sprint(arg.Value())
	}
	return args
}

func requireArgNames(t *testing.T, notice contracts.Notice, want ...string) map[string]string {
	t.Helper()
	args := argsOf(notice)
	if !slices.Equal(slices.Sorted(maps.Keys(args)), slices.Sorted(slices.Values(want))) {
		t.Fatalf("notice arguments are %v, want exactly %v", slices.Sorted(maps.Keys(args)), want)
	}
	return args
}

func reminderRig(t *testing.T, remind time.Duration, window approval.QuietHours) (*approvaldesk.Desk, *noticeGateway) {
	t.Helper()
	store := storeWithWindow(t, window)
	sessions := newSessionTable(tableNeeds{messages: clitext.NewMessages(), store: store})
	approvals := testApprovals(t, servedTo(sessions), remindedAfter(remind))
	gateway := newNoticeGateway()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	driver := testDriver(driverNeeds{name: "s1", following: followedBy(plugin.GatewaySet{Gateway: gateway}), quiet: quietGateOf(store, quietNoon, runAfter)})
	driver.Delivery.Start(ctx)
	sessions.register(driver)
	return approvals, gateway
}

func unansweredAsk(approvals *approvaldesk.Desk, wait time.Duration) approval.Decision {
	decision, _ := askDesk(context.Background(), approvals, "s1", approval.Request{Tool: "Bash", Subject: "make test"}, askPolicy(), approval.ModeAsk, wait)
	return decision
}

func TestAnUnansweredApprovalIsRelaidOnceToTheGateways(t *testing.T) {
	approvals, gateway := reminderRig(t, 50*time.Millisecond, approval.QuietHours{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		unansweredAsk(approvals, 400*time.Millisecond)
	}()

	record := awaitNotice(t, gateway)
	requireCode(t, record.notice, contracts.CodeApprovalReminder)
	args := requireArgNames(t, record.notice, "Name", "Approval")
	if args["Name"] != "s1" {
		t.Fatalf("the reminder names session %q, want s1", args["Name"])
	}
	pendingIDs := waitingIDs(approvals)
	if len(pendingIDs) != 1 || args["Approval"] != pendingIDs[0] {
		t.Fatalf("the reminder names approval %q, want the pending approval %v", args["Approval"], pendingIDs)
	}
	<-done
	select {
	case again := <-gateway.delivered:
		t.Fatalf("the reminder was relayed twice: %+v", again)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestTheApprovalReminderIsNotHeldByTheQuietWindow(t *testing.T) {
	approvals, gateway := reminderRig(t, 50*time.Millisecond, windowAroundNoon())

	unansweredAsk(approvals, 400*time.Millisecond)

	requireCode(t, awaitNotice(t, gateway).notice, contracts.CodeApprovalReminder)
}

func TestAZeroReminderDelayRelaysNothing(t *testing.T) {
	approvals, gateway := reminderRig(t, 0, approval.QuietHours{})

	unansweredAsk(approvals, 200*time.Millisecond)

	select {
	case record := <-gateway.delivered:
		t.Fatalf("a reminder was relayed with the delay at zero: %+v", record)
	case <-time.After(50 * time.Millisecond):
	}
}
