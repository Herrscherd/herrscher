package operatorpost_test

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
)

func TestAKilledDaemonLeavesItsWaitWithdrawnAndAbandoned(t *testing.T) {
	dir := t.TempDir()
	note(
		t, dir,
		operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-operator", Abandon: turnInterrupted("wait-1")},
		operatorpost.Record{Gateway: "lobby", Conversation: "hall", Message: "m-2", Token: "t-gateway", Abandon: turnInterrupted("wait-1")},
	)
	operator := &desk{}
	hall := &lobby{}

	restart(t, dir, operator, hall)

	if len(operator.withdrawn) != 1 || operator.withdrawn[0] != "m-1" {
		t.Fatalf("withdrawn = %v, want the operator's sign in notice m-1", operator.withdrawn)
	}
	if got := operator.timesAbandoned(); got != 1 {
		t.Fatalf("the operator conversation received the abandoned wait %d times, want 1: %v", got, operator.said)
	}
	if got := hall.timesAbandoned(); got != 1 {
		t.Fatalf("the gateway that cannot withdraw received the abandoned wait %d times, want 1: %v", got, hall.said)
	}
	records := noted(t, dir)
	if len(records) != 0 {
		t.Fatalf("records left after the restart = %+v, want none", records)
	}
}

func TestAKilledWaitIsAbandonedOncePerConversation(t *testing.T) {
	dir := t.TempDir()
	wait := turnInterrupted("wait-1")
	note(
		t, dir,
		operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-operator", Abandon: wait},
		operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-2", Token: "t-gateway", Abandon: wait},
	)
	operator := &desk{}

	restart(t, dir, operator)

	if len(operator.withdrawn) != 2 {
		t.Fatalf("withdrawn = %v, want both posts of the wait withdrawn", operator.withdrawn)
	}
	if got := operator.timesAbandoned(); got != 1 {
		t.Fatalf("the conversation received the abandoned wait %d times, want 1: %v", got, operator.said)
	}
}

func TestTwoWaitsInOneConversationAreAbandonedOneEach(t *testing.T) {
	dir := t.TempDir()
	note(
		t, dir,
		operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-first", Abandon: turnInterrupted("wait-1")},
		operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-2", Token: "t-second", Abandon: turnInterrupted("wait-2")},
	)
	operator := &desk{}

	restart(t, dir, operator)

	if got := operator.timesAbandoned(); got != 2 {
		t.Fatalf("the conversation received the abandoned waits %d times, want 2, one per wait: %v", got, operator.said)
	}
}

func TestAWithdrawalRefusedAtEveryRestartLeavesTheLedgerBounded(t *testing.T) {
	dir := t.TempDir()
	note(
		t, dir,
		operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-stuck"},
	)
	operator := &desk{refusals: 1 << 20}

	for range operatorpost.MaxLeftAttempts + 1 {
		restart(t, dir, operator)
	}

	left := noted(t, dir)
	if len(left) != 0 {
		t.Fatalf("ledger = %+v, want the record purged after %d refused withdrawals", left, operatorpost.MaxLeftAttempts)
	}
}

func TestAWithdrawalRefusedOnceIsRetriedAtTheNextRestart(t *testing.T) {
	dir := t.TempDir()
	note(
		t, dir,
		operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-once"},
	)
	operator := &desk{refusals: 2}

	restart(t, dir, operator)
	left := noted(t, dir)
	if len(left) != 1 {
		t.Fatalf("ledger = %+v, want the refused record kept for the next restart", left)
	}

	operator.refusals = 0
	restart(t, dir, operator)
	if left := noted(t, dir); len(left) != 0 {
		t.Fatalf("ledger = %+v, want nothing left after the withdrawal", left)
	}
}

func TestAPartlyDoneWaitIsDroppedOnceItsRestartsRunOut(t *testing.T) {
	dir := t.TempDir()
	note(
		t, dir,
		operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-partial", Abandon: turnInterrupted("wait-9")},
	)
	var logs bytes.Buffer
	ledger := ledgerIn(dir, slog.New(slog.NewTextHandler(&logs, nil)))
	operator := &desk{postRefusals: 1 << 20}

	for range operatorpost.MaxLeftAttempts + 1 {
		restartWith(t, ledger, operatorpost.Restart{Gateways: []gateway.Gateway{operator}})
	}

	left := noted(t, dir)
	if len(left) != 0 {
		t.Fatalf("ledger = %+v, want the partly done post dropped after %d refused restarts", left, operatorpost.MaxLeftAttempts)
	}
	if strings.Contains(logs.String(), "was not withdrawn") {
		t.Fatalf("the log says the withdrawal failed although it succeeded: %s", logs.String())
	}
	if !strings.Contains(logs.String(), "dropped from the ledger after its withdrawal or its abandoned notice was refused") {
		t.Fatalf("the purge warning does not say what was refused: %s", logs.String())
	}
}

func TestAWithdrawalRefusedAfterTheAbandonIsRetriedAloneAtTheNextRestart(t *testing.T) {
	dir := t.TempDir()
	note(
		t, dir,
		operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-after", Abandon: turnInterrupted("wait-4")},
	)
	operator := &desk{refusals: 2}

	restart(t, dir, operator)
	left := noted(t, dir)
	if len(left) != 1 || left[0].Abandon.Code != 0 {
		t.Fatalf("ledger = %+v, want the refused withdrawal kept with its abandoned message disarmed", left)
	}

	operator.refusals = 0
	restart(t, dir, operator)
	if left := noted(t, dir); len(left) != 0 {
		t.Fatalf("ledger = %+v, want nothing left after the retried withdrawal", left)
	}
	if got := operator.timesAbandoned(); got != 1 {
		t.Fatalf("the abandoned message was posted %d times, want 1: %v", got, operator.said)
	}
}

func TestAWithdrawnEntryWhoseAbandonIsRefusedIsSettledAtTheNextStartWithoutAnotherWithdrawal(t *testing.T) {
	dir := t.TempDir()
	note(
		t, dir,
		operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-n1", Abandon: turnInterrupted("wait-6")},
	)
	operator := &desk{postRefusals: 1}

	restart(t, dir, operator)
	if left := noted(t, dir); len(left) != 1 {
		t.Fatalf("ledger = %+v, want the entry kept while its abandoned message is refused", left)
	}

	operator.refusals = 1 << 20
	restart(t, dir, operator)
	if left := noted(t, dir); len(left) != 0 {
		t.Fatalf("ledger = %+v, want the entry settled once its abandoned message goes out, without a second withdrawal", left)
	}
	if got := operator.timesAbandoned(); got != 1 {
		t.Fatalf("the abandoned message was posted %d times, want 1: %v", got, operator.said)
	}
}

func TestARefusedWithdrawalOfASecondRecordOfTheSameWaitIsRetriedAloneWithOneAbandonedMessage(t *testing.T) {
	dir := t.TempDir()
	wait := turnInterrupted("wait-5")
	note(
		t, dir,
		operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-ok", Token: "t-ok", Abandon: wait},
		operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-refused", Token: "t-refused", Abandon: wait},
	)
	operator := &desk{refused: "m-refused"}

	restart(t, dir, operator)
	left := noted(t, dir)
	if len(left) != 1 || left[0].Token != "t-refused" || left[0].Abandon.Code != 0 || left[0].Attempts != 1 {
		t.Fatalf("ledger = %+v, want only the refused record kept, with its abandoned message disarmed and one attempt", left)
	}

	operator.refused = ""
	restart(t, dir, operator)
	if left := noted(t, dir); len(left) != 0 {
		t.Fatalf("ledger = %+v, want nothing left after the retried withdrawal", left)
	}
	if got := operator.timesAbandoned(); got != 1 {
		t.Fatalf("the abandoned message was posted %d times across both starts, want 1: %v", got, operator.said)
	}
}

func TestAGatewayThatCannotWithdrawSettlesItsEntryOnceItsAbandonedMessageIsPosted(t *testing.T) {
	dir := t.TempDir()
	note(
		t, dir,
		operatorpost.Record{Gateway: "lobby", Conversation: "hall", Message: "m-2", Token: "t-lobby", Abandon: turnInterrupted("wait-7")},
	)
	hall := &lobby{}

	restart(t, dir, hall)
	if left := noted(t, dir); len(left) != 0 {
		t.Fatalf("ledger = %+v, want the entry settled: a gateway that cannot withdraw has nothing left to retry", left)
	}
	if got := hall.timesAbandoned(); got != 1 {
		t.Fatalf("the abandoned message was posted %d times, want 1: %v", got, hall.said)
	}
}

func TestTheQuietHoursHoldTheAbandonedTurnButNotTheAbandonedSignIn(t *testing.T) {
	for _, tt := range []struct {
		code contracts.Code
		said int
	}{{contracts.CodeTurnInterrupted, 0}, {contracts.CodeMCPSignInRequired, 1}} {
		dir := t.TempDir()
		note(t, dir, operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-1", Abandon: operatorpost.NewWait(i18n.English, tt.code)})
		operator := &desk{}
		restartWith(t, ledgerIn(dir, discard()), operatorpost.Restart{Gateways: []gateway.Gateway{operator}, Quiet: alwaysQuiet()})
		if len(operator.said) != tt.said {
			t.Fatalf("code %v said %d times during the quiet hours, want %d", tt.code, len(operator.said), tt.said)
		}
		if left := noted(t, dir); len(left) != 0 {
			t.Fatalf("ledger = %+v, want the post settled", left)
		}
	}
}

func TestAPostReservedAndNeverSentIsDroppedAtTheNextStart(t *testing.T) {
	dir := t.TempDir()
	note(t, dir, operatorpost.Record{Gateway: "chat", Conversation: "room", Token: "t-reserved"})
	operator := &desk{}
	restart(t, dir, operator)
	if left := noted(t, dir); len(left) != 0 || len(operator.withdrawn) != 0 {
		t.Fatalf("ledger = %+v, withdrawn %v, want the reservation dropped without a withdrawal", left, operator.withdrawn)
	}
}

func TestAPostSentWhileAStartWithdrawsTheOldOnesStaysNoted(t *testing.T) {
	dir := t.TempDir()
	note(t, dir, operatorpost.Record{Gateway: "chat", Conversation: "other", Message: "m-1", Token: "t-old"})
	ledger := ledgerIn(dir, discard())
	speaker := &desk{}
	operator := &desk{beforeWithdraw: func() {
		if _, landed, err := ledger.SendPrivately(t.Context(), audienceOf(speaker), signInNotice(), operatorpost.Wait{}); err != nil || !landed {
			t.Errorf("SendPrivately during the withdrawal: landed %v, err %v", landed, err)
		}
	}}
	restartWith(t, ledger, operatorpost.Restart{Gateways: []gateway.Gateway{operator}})
	if left := noted(t, dir); len(left) != 1 || left[0].Message != "message-1" || left[0].Conversation != "room" {
		t.Fatalf("ledger = %+v, want only the post sent during the start", left)
	}
}

func TestAStartReachesTheOperatorPosterBehindADegradedGateway(t *testing.T) {
	dir := t.TempDir()
	note(t, dir, operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-1"})
	operator := &desk{}
	restart(t, dir, gateway.Degrade(operator))
	if left := noted(t, dir); len(left) != 0 || len(operator.withdrawn) != 1 {
		t.Fatalf("ledger = %+v, withdrawn %v, want the post withdrawn through the degraded gateway", left, operator.withdrawn)
	}
}

func TestTheRemindersStillVisibleAreReturnedAndNeverDropped(t *testing.T) {
	dir := t.TempDir()
	note(t, dir, operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-1", Instance: "box", NoticeID: "due"})
	operator := &desk{refusals: 1 << 20}
	var kept []operatorpost.Record
	for range operatorpost.MaxLeftAttempts + 1 {
		kept = restart(t, dir, operator)
	}
	if len(kept) != 1 || kept[0].NoticeID != "due" {
		t.Fatalf("reminders returned = %+v, want the one still visible", kept)
	}
	operator.refusals = 0
	ledger := ledgerIn(dir, discard())
	gateways := func() []gateway.Gateway { return []gateway.Gateway{operator} }
	if !ledger.WithdrawReminder(operatorpost.Reminder{Instance: "box", NoticeID: "due"}, gateways)(t.Context()) {
		t.Fatal("the reminder is still visible although the gateway accepts its withdrawal")
	}
	if left := noted(t, dir); len(left) != 0 {
		t.Fatalf("ledger = %+v, want the withdrawn reminder forgotten", left)
	}
}

func TestARecordTheStartHadNoTimeToTryKeepsItsAttemptsAndItsReminder(t *testing.T) {
	dir := t.TempDir()
	note(
		t, dir,
		operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-1", Attempts: operatorpost.MaxLeftAttempts - 1},
		operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-2", Token: "t-2", Instance: "box", NoticeID: "due"},
	)
	before := noted(t, dir)
	operator := &desk{}
	expired, cancel := context.WithCancel(t.Context())
	cancel()

	kept, err := ledgerIn(dir, discard()).WithdrawLeft(expired, operatorpost.Restart{Gateways: []gateway.Gateway{operator}})
	if err != nil {
		t.Fatalf("WithdrawLeft: %v", err)
	}

	if left := noted(t, dir); !slices.Equal(left, before) {
		t.Fatalf("ledger = %+v, want it untouched: %+v", left, before)
	}
	if len(kept) != 1 || kept[0].Token != "t-2" {
		t.Fatalf("reminders returned = %+v, want the one still visible", kept)
	}
	if len(operator.withdrawn) != 0 {
		t.Fatalf("withdrawn = %v, want nothing tried once the time is over", operator.withdrawn)
	}
}
