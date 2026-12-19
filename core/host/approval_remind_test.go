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
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func reminderRig(t *testing.T, remind time.Duration, window state.QuietHours) (*approvalTable, *sessionTable, *noticeGateway) {
	t.Helper()
	store := storeWithWindow(t, window)
	if _, err := store.ChangeNotifications(func(current state.Notifications) (state.Notifications, error) {
		current.Remind = remind
		return current, nil
	}); err != nil {
		t.Fatalf("ChangeNotifications: %v", err)
	}
	approvals := newApprovalTable(io.Discard).withNotifications(store)
	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	gateway := newNoticeGateway()
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go driver.deliverNotices(ctx)
	sessions.register("s1", driver)
	return approvals, sessions, gateway
}

func unansweredAsk(approvals *approvalTable, sessions *sessionTable, wait time.Duration) approval.Decision {
	decision, _ := decideApproval(context.Background(), approvals, sessions, "s1", approval.Request{Tool: "Bash", Subject: "make test"}, askPolicy(), approval.ModeAsk, wait, 0)
	return decision
}

func TestAnUnansweredApprovalIsRelaidOnceToTheGateways(t *testing.T) {
	approvals, sessions, gateway := reminderRig(t, 50*time.Millisecond, state.QuietHours{})

	unansweredAsk(approvals, sessions, 400*time.Millisecond)

	record := awaitNotice(t, gateway)
	rendered, err := contracts.NewRenderer().Render(i18n.English, record.notice)
	if err != nil || record.notice.Code != contracts.CodeUnexpected || !strings.Contains(rendered, "approve allow|deny") {
		t.Fatalf("relayed %+v, want the approval reminder naming the answer command", record)
	}
	select {
	case again := <-gateway.delivered:
		t.Fatalf("the reminder was relayed twice: %+v", again)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestTheApprovalReminderIsNotHeldByTheQuietWindow(t *testing.T) {
	approvals, sessions, gateway := reminderRig(t, 50*time.Millisecond, windowAroundNoon())

	unansweredAsk(approvals, sessions, 400*time.Millisecond)

	awaitNotice(t, gateway)
}

func TestAZeroReminderDelayRelaysNothing(t *testing.T) {
	approvals, sessions, gateway := reminderRig(t, 0, state.QuietHours{})

	unansweredAsk(approvals, sessions, 200*time.Millisecond)

	select {
	case record := <-gateway.delivered:
		t.Fatalf("a reminder was relayed with the delay at zero: %+v", record)
	case <-time.After(50 * time.Millisecond):
	}
}
