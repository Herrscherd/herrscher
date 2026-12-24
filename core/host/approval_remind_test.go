package host

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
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

type fixedSettings struct {
	remind time.Duration
}

func (f fixedSettings) Notifications() state.Notifications {
	return state.Notifications{Remind: f.remind}
}

func reminderRig(t *testing.T, remind time.Duration, window state.QuietHours) (*approvalTable, *sessionTable, *noticeGateway) {
	t.Helper()
	store := storeWithWindow(t, window)
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard).withNotifications(fixedSettings{remind: remind})
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	sessions.store = store
	sessions.quiet = noticeGate{store: store, now: quietNoon}
	gateway := newNoticeGateway()
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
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
	done := make(chan struct{})
	go func() {
		defer close(done)
		unansweredAsk(approvals, sessions, 400*time.Millisecond)
	}()

	record := awaitNotice(t, gateway)
	requireCode(t, record.notice, contracts.CodeApprovalReminder)
	args := requireArgNames(t, record.notice, "Name", "Approval")
	if args["Name"] != "s1" {
		t.Fatalf("the reminder names session %q, want s1", args["Name"])
	}
	approvals.mu.Lock()
	pendingIDs := slices.Collect(maps.Keys(approvals.m))
	approvals.mu.Unlock()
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
	approvals, sessions, gateway := reminderRig(t, 50*time.Millisecond, windowAroundNoon())

	unansweredAsk(approvals, sessions, 400*time.Millisecond)

	requireCode(t, awaitNotice(t, gateway).notice, contracts.CodeApprovalReminder)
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

func TestAnAnswerAlreadyGivenIsNotFollowedByAReminder(t *testing.T) {
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard).withNotifications(fixedSettings{remind: time.Nanosecond})
	pending := &pendingApproval{answer: make(chan approvalVerdict, 1)}
	reminders := 0
	for range 200 {
		pending.answer <- approvalVerdict{decision: approval.Allow}
		verdict, _ := approvals.awaitVerdict(context.Background(), pending, time.Second, func() { reminders++ })
		if verdict.decision != approval.Allow {
			t.Fatalf("the buffered answer was lost: got %+v", verdict)
		}
	}
	if reminders != 0 {
		t.Fatalf("%d reminders sent after an answer was already waiting, want none", reminders)
	}
}
