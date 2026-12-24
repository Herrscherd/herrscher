package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/connectors"
)

type withdrawingGateway struct {
	contracts.Gateway

	err       error
	withdrawn []contracts.MessageID
}

func (g *withdrawingGateway) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: "chat"}
}

func (g *withdrawingGateway) PostNoticeForOperator(context.Context, contracts.Conversation, i18n.Language, contracts.Notice) (contracts.MessageID, error) {
	return "", errors.New("the post is not part of this test")
}

func (g *withdrawingGateway) WithdrawForOperator(_ context.Context, _ contracts.Conversation, msg contracts.MessageID) error {
	g.withdrawn = append(g.withdrawn, msg)
	return g.err
}

func postedNoticeVerbs(t *testing.T, notice connectors.ReminderKey) (*connectorVerbs, *operatorPostLedger) {
	t.Helper()
	ledger := newOperatorPostLedger(t.TempDir())
	record := operatorPostRecord{Gateway: "chat", Conversation: "conv-1", Message: "message-1", Token: "token-1", Instance: notice.Instance, NoticeID: notice.NoticeID}
	if err := ledger.change(func(records []operatorPostRecord) []operatorPostRecord { return append(records, record) }); err != nil {
		t.Fatalf("change: %v", err)
	}
	return &connectorVerbs{reminders: connectors.NewReminders(), ledger: ledger}, ledger
}

func deliverWithdrawal(t *testing.T, verbs *connectorVerbs, gateway *withdrawingGateway, id string) bool {
	t.Helper()
	gateways := func() []Deps { return []Deps{{Gateway: gateway}} }
	delivered, err := verbs.reminders.Deliver(t.Context(), verbs.noticeBoard(&noticeSlot{}, nil, gateways), "charlie", contracts.OperatorNotice{ID: id, Withdraw: true})
	if err != nil {
		t.Fatalf("deliverNotice withdrawal: %v", err)
	}
	return delivered
}

func TestAWithdrawalNoticeWithdrawsThePostedMessageUnderItsID(t *testing.T) {
	key := connectors.ReminderKey{Instance: "charlie", NoticeID: "notice-1"}
	verbs, ledger := postedNoticeVerbs(t, key)
	gateway := &withdrawingGateway{}
	if !deliverWithdrawal(t, verbs, gateway, "notice-1") {
		t.Fatal("the withdrawal was not acknowledged")
	}
	if len(gateway.withdrawn) != 1 || gateway.withdrawn[0] != "message-1" {
		t.Fatalf("withdrawn %v, want [message-1]", gateway.withdrawn)
	}
	records, err := ledger.load()
	if err != nil || len(records) != 0 {
		t.Fatalf("ledger after withdrawal = %+v, %v, want no record", records, err)
	}
}

func TestAWithdrawalNoticeAlreadyAbsentIsAcknowledged(t *testing.T) {
	key := connectors.ReminderKey{Instance: "charlie", NoticeID: "notice-1"}
	verbs, ledger := postedNoticeVerbs(t, key)
	gateway := &withdrawingGateway{err: contracts.ErrMessageAbsent}
	if !deliverWithdrawal(t, verbs, gateway, "notice-1") {
		t.Fatal("a message already absent was not acknowledged as withdrawn")
	}
	records, err := ledger.load()
	if err != nil {
		t.Fatalf("ledger.load: %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("ledger kept %+v after an absent message", records)
	}
}

func TestAWithdrawalNoticeWithNothingPostedIsAcknowledgedWithoutAGatewayCall(t *testing.T) {
	verbs := &connectorVerbs{reminders: connectors.NewReminders(), ledger: newOperatorPostLedger(t.TempDir())}
	gateway := &withdrawingGateway{}
	if !deliverWithdrawal(t, verbs, gateway, "notice-9") {
		t.Fatal("a withdrawal of an unknown notice was not acknowledged")
	}
	if len(gateway.withdrawn) != 0 {
		t.Fatalf("gateway called for %v, want no call", gateway.withdrawn)
	}
}

func TestARefusedWithdrawalNoticeIsKeptPendingAndNotAcknowledged(t *testing.T) {
	key := connectors.ReminderKey{Instance: "charlie", NoticeID: "notice-1"}
	verbs, ledger := postedNoticeVerbs(t, key)
	gateway := &withdrawingGateway{err: errors.New("the gateway refused the withdrawal")}
	if deliverWithdrawal(t, verbs, gateway, "notice-1") {
		t.Fatal("a refused withdrawal was acknowledged")
	}
	if !verbs.reminders.Pending(key) {
		t.Fatal("a refused withdrawal was not kept pending")
	}
	records, err := ledger.load()
	if err != nil {
		t.Fatalf("ledger.load: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("ledger = %+v, want the record kept for the retry", records)
	}
}
