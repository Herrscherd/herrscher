package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
)

type withdrawingGateway struct {
	gateway.Gateway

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

func postedNoticeVerbs(t *testing.T, notice connectors.ReminderKey) (remindingConnector, string) {
	t.Helper()
	dir := t.TempDir()
	notePosts(t, dir, operatorpost.Record{Gateway: "chat", Conversation: "conv-1", Message: "message-1", Token: "token-1", Instance: notice.Instance, NoticeID: notice.NoticeID})
	return remindingFamily(t, operatorLedgerIn(dir), offlineLine{}), dir
}

func deliverWithdrawal(t *testing.T, verbs remindingConnector, chatGateway *withdrawingGateway, id string) bool {
	t.Helper()
	gateways := func() []Deps { return []Deps{{Gateway: chatGateway}} }
	delivered, err := verbs.Deliver(t.Context(), currentGateways(gateways), "charlie", connector.OperatorNotice{ID: id, Withdraw: true})
	if err != nil {
		t.Fatalf("deliverNotice withdrawal: %v", err)
	}
	return delivered
}

func TestAWithdrawalNoticeWithdrawsThePostedMessageUnderItsID(t *testing.T) {
	key := connectors.ReminderKey{Instance: "charlie", NoticeID: "notice-1"}
	verbs, dir := postedNoticeVerbs(t, key)
	chatGateway := &withdrawingGateway{}
	if !deliverWithdrawal(t, verbs, chatGateway, "notice-1") {
		t.Fatal("the withdrawal was not acknowledged")
	}
	if len(chatGateway.withdrawn) != 1 || chatGateway.withdrawn[0] != "message-1" {
		t.Fatalf("withdrawn %v, want [message-1]", chatGateway.withdrawn)
	}
	if records := notedPosts(t, dir); len(records) != 0 {
		t.Fatalf("ledger after withdrawal = %+v, want no record", records)
	}
}

func TestAWithdrawalNoticeAlreadyAbsentIsAcknowledged(t *testing.T) {
	key := connectors.ReminderKey{Instance: "charlie", NoticeID: "notice-1"}
	verbs, dir := postedNoticeVerbs(t, key)
	chatGateway := &withdrawingGateway{err: gateway.ErrMessageAbsent}
	if !deliverWithdrawal(t, verbs, chatGateway, "notice-1") {
		t.Fatal("a message already absent was not acknowledged as withdrawn")
	}
	records := notedPosts(t, dir)
	if len(records) != 0 {
		t.Fatalf("ledger kept %+v after an absent message", records)
	}
}

func TestAWithdrawalNoticeWithNothingPostedIsAcknowledgedWithoutAGatewayCall(t *testing.T) {
	verbs := remindingFamily(t, operatorLedgerIn(t.TempDir()), offlineLine{})
	chatGateway := &withdrawingGateway{}
	if !deliverWithdrawal(t, verbs, chatGateway, "notice-9") {
		t.Fatal("a withdrawal of an unknown notice was not acknowledged")
	}
	if len(chatGateway.withdrawn) != 0 {
		t.Fatalf("gateway called for %v, want no call", chatGateway.withdrawn)
	}
}

func TestARefusedWithdrawalNoticeIsKeptPendingAndNotAcknowledged(t *testing.T) {
	key := connectors.ReminderKey{Instance: "charlie", NoticeID: "notice-1"}
	verbs, dir := postedNoticeVerbs(t, key)
	chatGateway := &withdrawingGateway{err: errors.New("the gateway refused the withdrawal")}
	if deliverWithdrawal(t, verbs, chatGateway, "notice-1") {
		t.Fatal("a refused withdrawal was acknowledged")
	}
	if !verbs.reminders.Pending(key) {
		t.Fatal("a refused withdrawal was not kept pending")
	}
	records := notedPosts(t, dir)
	if len(records) != 1 {
		t.Fatalf("ledger = %+v, want the record kept for the retry", records)
	}
}
