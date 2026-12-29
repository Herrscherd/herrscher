package host

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
)

type privateErrorGateway struct {
	gateway.Gateway

	id             contracts.MessageID
	err            error
	calls          int
	refuseWithdraw bool
	withdrawn      []contracts.MessageID
	posts          chan struct{}
}

func (g *privateErrorGateway) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: "chat"}
}

func (g *privateErrorGateway) PostNoticeForOperator(context.Context, contracts.Conversation, i18n.Language, contracts.Notice) (contracts.MessageID, error) {
	g.calls++
	select {
	case g.posts <- struct{}{}:
	default:
	}
	return g.id, g.err
}

func (g *privateErrorGateway) WithdrawForOperator(_ context.Context, _ contracts.Conversation, msg contracts.MessageID) error {
	if g.refuseWithdraw {
		return errors.New("the gateway refused the withdrawal")
	}
	g.withdrawn = append(g.withdrawn, msg)
	return nil
}

func sessionOwning(chatGateway gateway.Gateway) *sessionTable {
	return tableOf(testDriver(driverNeeds{name: "alpha", following: followedBy(plugin.GatewaySet{Gateway: chatGateway})}))
}

func operatorThrough(table *sessionTable) daemonLine {
	return daemonLine{sessions: table, languages: spokenLanguages{fallback: fixedLanguageSource(i18n.English)}}
}

type fakeRemover struct{}

func (fakeRemover) Remove(context.Context, string) (connectors.RevocationOutcome, error) {
	return connectors.RevocationConfirmed, nil
}

func TestAnIdentifierReturnedWithAnErrorIsNotAcknowledgedOnTheReminderPath(t *testing.T) {
	chatGateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), posts: make(chan struct{}, 1)}
	acknowledged := make(chan []string, 8)
	_, halt := runNoticeHost(t, operatorThrough(sessionOwning(chatGateway)), acknowledged)
	select {
	case <-chatGateway.posts:
	case <-time.After(10 * time.Second):
		t.Fatal("the notice was never posted, so the acknowledgement is not tested")
	}
	halt()
	select {
	case ids := <-acknowledged:
		t.Fatalf("acknowledged %v although the only post returned an identifier with an error", ids)
	default:
	}
}

func TestAPostedReminderIsNotWithdrawnAtRestart(t *testing.T) {
	chatGateway := &privateErrorGateway{id: "message-1"}
	ledger := operatorLedgerIn(t.TempDir())
	verbs := remindingFamily(t, ledger, operatorThrough(sessionOwning(chatGateway)))
	notice := connector.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	posted, err := verbs.Deliver(t.Context(), nil, "family-b", notice)
	if err != nil || !posted {
		t.Fatalf("deliverNotice = %v, %v, want a landed reminder", posted, err)
	}
	if _, err := ledger.WithdrawLeft(t.Context(), operatorpost.Restart{Gateways: []gateway.Gateway{chatGateway}}); err != nil {
		t.Fatalf("withdrawLeft: %v", err)
	}
	if len(chatGateway.withdrawn) != 0 {
		t.Fatalf("withdrawn %v after the restart, want a landed reminder kept", chatGateway.withdrawn)
	}
}

func TestAReminderReturnedWithAnErrorLeavesNoMessageAcrossPeriods(t *testing.T) {
	chatGateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post")}
	slot := operatorThrough(sessionOwning(chatGateway))
	verbs := remindingFamily(t, operatorLedgerIn(t.TempDir()), slot)
	for range 3 {
		posted, err := verbs.Deliver(t.Context(), nil, "family-b", connector.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"})
		if posted || err == nil {
			t.Fatalf("deliverNotice = %v, %v, want an unconfirmed reminder each period", posted, err)
		}
	}
	if chatGateway.calls != 3 {
		t.Fatalf("posts = %d, want one post per period", chatGateway.calls)
	}
	if len(chatGateway.withdrawn) != chatGateway.calls {
		t.Fatalf("withdrawn %d of %d posts, want every message left by an unconfirmed reminder withdrawn", len(chatGateway.withdrawn), chatGateway.calls)
	}
}

func TestAReminderWhoseWithdrawalIsRefusedLeavesAtMostOneMessage(t *testing.T) {
	chatGateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	slot := operatorThrough(sessionOwning(chatGateway))
	verbs := remindingFamily(t, operatorLedgerIn(t.TempDir()), slot)
	for range 3 {
		posted, err := verbs.Deliver(t.Context(), nil, "family-b", connector.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"})
		if posted || err == nil {
			t.Fatalf("deliverNotice = %v, %v, want an unconfirmed reminder each period", posted, err)
		}
	}
	if chatGateway.calls != 1 {
		t.Fatalf("posts = %d, want no repost while the withdrawal is refused", chatGateway.calls)
	}
	if visible := chatGateway.calls - len(chatGateway.withdrawn); visible > 1 {
		t.Fatalf("%d messages visible, want at most one per reminder", visible)
	}
}

func TestAReminderWhoseWithdrawalSucceedsLaterIsRepostedOnce(t *testing.T) {
	chatGateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	slot := operatorThrough(sessionOwning(chatGateway))
	verbs := remindingFamily(t, operatorLedgerIn(t.TempDir()), slot)
	notice := connector.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	if _, err := verbs.Deliver(t.Context(), nil, "family-b", notice); err == nil {
		t.Fatal("first period: want the unconfirmed post reported")
	}
	chatGateway.refuseWithdraw = false
	verbs.RetryWithdrawals(t.Context())
	if _, err := verbs.Deliver(t.Context(), nil, "family-b", notice); err == nil {
		t.Fatal("second period: want the unconfirmed post reported")
	}
	if chatGateway.calls != 2 {
		t.Fatalf("posts = %d, want exactly one repost once the withdrawal succeeds", chatGateway.calls)
	}
	if visible := chatGateway.calls - len(chatGateway.withdrawn); visible != 0 {
		t.Fatalf("%d messages visible at the end, want none", visible)
	}
	if retained := verbs.reminders.Pending(connectors.ReminderKey{Instance: "family-b", NoticeID: "notice-1"}); retained {
		t.Fatal("a withdrawal confirmed later is still pending in memory, want it dropped")
	}
}

func TestAReminderWhoseWithdrawalIsRefusedIsWithdrawnAtRestart(t *testing.T) {
	chatGateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	dir := t.TempDir()
	verbs := remindingFamily(t, operatorLedgerIn(dir), operatorThrough(sessionOwning(chatGateway)))
	notice := connector.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	if _, err := verbs.Deliver(t.Context(), nil, "family-b", notice); err == nil {
		t.Fatal("deliverNotice: want the unconfirmed post reported")
	}
	restarted := operatorLedgerIn(dir)
	if records := notedPosts(t, dir); len(records) != 1 {
		t.Fatalf("ledger after the refusal = %v, want the visible message recorded", records)
	}
	chatGateway.refuseWithdraw = false
	if _, err := restarted.WithdrawLeft(t.Context(), operatorpost.Restart{Gateways: []gateway.Gateway{chatGateway}}); err != nil {
		t.Fatalf("withdrawLeft: %v", err)
	}
	if !slices.Equal(chatGateway.withdrawn, []contracts.MessageID{"message-1"}) {
		t.Fatalf("withdrawn %v after the restart, want the refused message withdrawn", chatGateway.withdrawn)
	}
	if records := notedPosts(t, dir); len(records) != 0 {
		t.Fatalf("ledger after the restart = %v, want no entry left", records)
	}
}

func TestAReminderWhoseInstanceIsRemovedDropsItsPendingWithdrawal(t *testing.T) {
	chatGateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	slot := operatorThrough(sessionOwning(chatGateway))
	verbs := remindingFamily(t, operatorLedgerIn(t.TempDir()), slot)
	notice := connector.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	if _, err := verbs.Deliver(t.Context(), nil, "family-b", notice); err == nil {
		t.Fatal("deliverNotice: want the unconfirmed post reported")
	}
	chatGateway.refuseWithdraw = false
	if _, err := connectors.NewRetirement(fakeRemover{}, verbs.reminders, func(string) {}).Retire(t.Context(), "family-b"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if retained := verbs.reminders.Pending(connectors.ReminderKey{Instance: "family-b", NoticeID: "notice-1"}); retained {
		t.Fatal("the instance was removed: its pending withdrawal is still kept in memory")
	}
	if !slices.Equal(chatGateway.withdrawn, []contracts.MessageID{"message-1"}) {
		t.Fatalf("withdrawn %v, want the message of the removed instance withdrawn", chatGateway.withdrawn)
	}
}

func TestAReminderWhoseNoticeVanishesIsWithdrawnAtTheNextPeriod(t *testing.T) {
	chatGateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	dir := t.TempDir()
	slot := operatorThrough(sessionOwning(chatGateway))
	verbs := remindingFamily(t, operatorLedgerIn(dir), slot)
	notice := connector.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	if _, err := verbs.Deliver(t.Context(), nil, "family-b", notice); err == nil {
		t.Fatal("deliverNotice: want the unconfirmed post reported")
	}
	chatGateway.refuseWithdraw = false
	verbs.reminders.Retry(t.Context())
	if retained := verbs.reminders.Pending(connectors.ReminderKey{Instance: "family-b", NoticeID: "notice-1"}); retained {
		t.Fatal("the notice is gone and its withdrawal was confirmed: the entry is still kept in memory")
	}
	if !slices.Equal(chatGateway.withdrawn, []contracts.MessageID{"message-1"}) {
		t.Fatalf("withdrawn %v, want the message of the vanished notice withdrawn", chatGateway.withdrawn)
	}
	if records := notedPosts(t, dir); len(records) != 0 {
		t.Fatalf("ledger = %v, want no entry left", records)
	}
}

func TestAReminderWhoseWithdrawalIsRefusedAcrossARestartIsNotRepostedUntilItIsWithdrawn(t *testing.T) {
	chatGateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	dir := t.TempDir()
	notice := connector.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	before := remindingFamily(t, operatorLedgerIn(dir), operatorThrough(sessionOwning(chatGateway)))
	if _, err := before.Deliver(t.Context(), nil, "family-b", notice); err == nil {
		t.Fatal("first run: want the unconfirmed post reported")
	}
	after := remindingFamily(t, operatorLedgerIn(dir), operatorThrough(sessionOwning(chatGateway)))
	familiesOf(after).WithdrawLeft(t.Context(), currentGateways(func() []Deps { return []Deps{{Gateway: chatGateway}} }))
	if !after.reminders.Pending(connectors.ReminderKey{Instance: "family-b", NoticeID: "notice-1"}) {
		t.Fatal("restart: the refused withdrawal is not kept as pending for its notice")
	}
	if _, err := after.Deliver(t.Context(), nil, "family-b", notice); !errors.Is(err, connectors.ErrWithdrawPending) {
		t.Fatalf("deliverNotice after restart = %v, want the pending withdrawal refusal", err)
	}
	if chatGateway.calls != 1 {
		t.Fatalf("posts = %d after restart with the withdrawal still refused, want no repost", chatGateway.calls)
	}
	chatGateway.refuseWithdraw = false
	chatGateway.err = nil
	after.RetryWithdrawals(t.Context())
	if posted, err := after.Deliver(t.Context(), nil, "family-b", notice); err != nil || !posted {
		t.Fatalf("deliverNotice once withdrawn = %v, %v, want one repost", posted, err)
	}
	if chatGateway.calls != 2 {
		t.Fatalf("posts = %d, want exactly one repost once the withdrawal succeeds", chatGateway.calls)
	}
	if !slices.Equal(chatGateway.withdrawn, []contracts.MessageID{"message-1"}) {
		t.Fatalf("withdrawn %v, want the refused message withdrawn", chatGateway.withdrawn)
	}
	if records := notedPosts(t, dir); len(records) != 0 {
		t.Fatalf("ledger = %v, want no entry left", records)
	}
}

func TestASignInLinkTheGatewayDidNotConfirmIsUnconfirmedAndCanBeWithdrawn(t *testing.T) {
	chatGateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post")}
	posts := connectorPosts{line: operatorThrough(sessionOwning(chatGateway)), ledger: operatorLedgerIn(t.TempDir())}
	withdraw, err := posts.Link(t.Context(), "alpha", contracts.Notice{Code: contracts.CodeConnectorSignIn})
	if !errors.Is(err, operatorpost.ErrLinkUnconfirmed) || errors.Is(err, connectors.ErrSignInNowhere) {
		t.Fatalf("Link = %v, want the unconfirmed post and no claim that no session reads the operator", err)
	}
	if !withdraw(t.Context()) || !slices.Contains(chatGateway.withdrawn, "message-1") {
		t.Fatalf("withdrawn %v, want the link withdrawn", chatGateway.withdrawn)
	}
}
