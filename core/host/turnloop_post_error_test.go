package host

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
)

type privateErrorGateway struct {
	contracts.Gateway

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

func sessionOwning(gateway contracts.Gateway) *sessionTable {
	driver := &sessionDriver{name: "alpha", noticeLog: slog.New(slog.DiscardHandler), gateways: []contracts.GatewaySet{{Gateway: gateway}}}
	return &sessionTable{m: map[string]*sessionDriver{"alpha": driver}}
}

func operatorThrough(table *sessionTable) *noticeSlot {
	slot := &noticeSlot{}
	slot.bindOperator(operatorChannel{
		reaches: table.reachesOperator,
		post: func(ctx context.Context, session string, notice contracts.Notice, ledger *operatorPostLedger) (func(context.Context) bool, bool, error) {
			return table.postToOperator(ctx, session, notice, abandonedWait{}, ledger)
		},
	})
	return slot
}

func noticeVerbs(ledger *operatorPostLedger) *connectorVerbs {
	return &connectorVerbs{
		reminders: connectors.NewReminders(),
		family:    noticeRunFamily,
		hosts:     clitext.NewMessages(),
		lang:      func() i18n.Language { return i18n.English },
		ledger:    ledger,
	}
}

type fakeRemover struct{}

func (fakeRemover) Remove(context.Context, string) (connectors.RevocationOutcome, error) {
	return connectors.RevocationConfirmed, nil
}

func TestAnIdentifierReturnedWithAnErrorIsNeverAcknowledged(t *testing.T) {
	driver := &sessionDriver{name: "alpha", noticeLog: slog.New(slog.DiscardHandler)}
	gateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post")}
	targets := []operatorTarget{{poster: gateway, conv: contracts.Conversation{Gateway: "chat", ID: "room"}}}
	_, landed, err := driver.postForOperator(t.Context(), contracts.Notice{Code: contracts.CodeConnectorNotice, Args: []contracts.Arg{contracts.Text(noticeTextParam, "link")}}, abandonedWait{}, targets)
	if err != nil {
		t.Fatalf("postForOperator: %v", err)
	}
	if landed {
		t.Fatal("postForOperator reported a landed post for an identifier returned with an error, want none")
	}
}

func TestAnIdentifierReturnedWithAnErrorIsWithdrawnOnAbandon(t *testing.T) {
	driver := &sessionDriver{name: "alpha", noticeLog: slog.New(slog.DiscardHandler)}
	gateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post")}
	targets := []operatorTarget{{poster: gateway, conv: contracts.Conversation{Gateway: "chat", ID: "room"}}}
	posts, _, err := driver.postForOperator(t.Context(), contracts.Notice{Code: contracts.CodeConnectorNotice, Args: []contracts.Arg{contracts.Text(noticeTextParam, "link")}}, abandonedWait{}, targets)
	if err != nil {
		t.Fatalf("postForOperator: %v", err)
	}
	driver.withdrawForOperator(t.Context(), posts)
	if !slices.Contains(gateway.withdrawn, "message-1") {
		t.Fatalf("withdrawn %v, want message-1 withdrawn on abandon", gateway.withdrawn)
	}
}

func TestAnIdentifierReturnedWithAnErrorIsWithdrawnAtRestart(t *testing.T) {
	driver := &sessionDriver{name: "alpha", noticeLog: slog.New(slog.DiscardHandler)}
	gateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post")}
	targets := []operatorTarget{{poster: gateway, conv: contracts.Conversation{Gateway: "chat", ID: "room"}}}
	ledger := newOperatorPostLedger(t.TempDir())
	reserved, err := ledger.reserve(pendingRecordsOf(targets, abandonedWait{}))
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	posts, _, err := driver.postForOperator(t.Context(), contracts.Notice{Code: contracts.CodeConnectorNotice, Args: []contracts.Arg{contracts.Text(noticeTextParam, "link")}}, abandonedWait{}, targets)
	if err != nil {
		t.Fatalf("postForOperator: %v", err)
	}
	if err := ledger.settle(reserved, posts); err != nil {
		t.Fatalf("settle: %v", err)
	}
	if _, err := ledger.withdrawLeft(t.Context(), []Deps{{Gateway: gateway}}, nil); err != nil {
		t.Fatalf("withdrawLeft: %v", err)
	}
	if !slices.Contains(gateway.withdrawn, "message-1") {
		t.Fatalf("withdrawn %v after the restart, want message-1 withdrawn", gateway.withdrawn)
	}
}

func TestAnIdentifierReturnedWithAnErrorIsNotAcknowledgedOnTheReminderPath(t *testing.T) {
	gateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), posts: make(chan struct{}, 1)}
	acknowledged := make(chan []string, 8)
	_, halt := runNoticeHost(t, operatorThrough(sessionOwning(gateway)), []string{"alpha"}, acknowledged)
	select {
	case <-gateway.posts:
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
	gateway := &privateErrorGateway{id: "message-1"}
	ledger := newOperatorPostLedger(t.TempDir())
	verbs := noticeVerbs(ledger)
	notice := contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	posted, err := verbs.reminders.Deliver(t.Context(), verbs.noticeBoard(operatorThrough(sessionOwning(gateway)), []string{"alpha"}, nil), "family-b", notice)
	if err != nil || !posted {
		t.Fatalf("deliverNotice = %v, %v, want a landed reminder", posted, err)
	}
	if _, err := ledger.withdrawLeft(t.Context(), []Deps{{Gateway: gateway}}, nil); err != nil {
		t.Fatalf("withdrawLeft: %v", err)
	}
	if len(gateway.withdrawn) != 0 {
		t.Fatalf("withdrawn %v after the restart, want a landed reminder kept", gateway.withdrawn)
	}
}

func TestAReminderReturnedWithAnErrorLeavesNoMessageAcrossPeriods(t *testing.T) {
	gateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post")}
	verbs := noticeVerbs(newOperatorPostLedger(t.TempDir()))
	slot := operatorThrough(sessionOwning(gateway))
	for range 3 {
		posted, err := verbs.reminders.Deliver(t.Context(), verbs.noticeBoard(slot, []string{"alpha"}, nil), "family-b", contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"})
		if posted || err == nil {
			t.Fatalf("deliverNotice = %v, %v, want an unconfirmed reminder each period", posted, err)
		}
	}
	if gateway.calls != 3 {
		t.Fatalf("posts = %d, want one post per period", gateway.calls)
	}
	if len(gateway.withdrawn) != gateway.calls {
		t.Fatalf("withdrawn %d of %d posts, want every message left by an unconfirmed reminder withdrawn", len(gateway.withdrawn), gateway.calls)
	}
}

func TestAReminderWhoseWithdrawalIsRefusedLeavesAtMostOneMessage(t *testing.T) {
	gateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	verbs := noticeVerbs(newOperatorPostLedger(t.TempDir()))
	slot := operatorThrough(sessionOwning(gateway))
	for range 3 {
		posted, err := verbs.reminders.Deliver(t.Context(), verbs.noticeBoard(slot, []string{"alpha"}, nil), "family-b", contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"})
		if posted || err == nil {
			t.Fatalf("deliverNotice = %v, %v, want an unconfirmed reminder each period", posted, err)
		}
	}
	if gateway.calls != 1 {
		t.Fatalf("posts = %d, want no repost while the withdrawal is refused", gateway.calls)
	}
	if visible := gateway.calls - len(gateway.withdrawn); visible > 1 {
		t.Fatalf("%d messages visible, want at most one per reminder", visible)
	}
}

func TestAReminderWhoseWithdrawalSucceedsLaterIsRepostedOnce(t *testing.T) {
	gateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	verbs := noticeVerbs(newOperatorPostLedger(t.TempDir()))
	slot := operatorThrough(sessionOwning(gateway))
	notice := contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	if _, err := verbs.reminders.Deliver(t.Context(), verbs.noticeBoard(slot, []string{"alpha"}, nil), "family-b", notice); err == nil {
		t.Fatal("first period: want the unconfirmed post reported")
	}
	gateway.refuseWithdraw = false
	retryPeriod(verbs, slot)
	if _, err := verbs.reminders.Deliver(t.Context(), verbs.noticeBoard(slot, []string{"alpha"}, nil), "family-b", notice); err == nil {
		t.Fatal("second period: want the unconfirmed post reported")
	}
	if gateway.calls != 2 {
		t.Fatalf("posts = %d, want exactly one repost once the withdrawal succeeds", gateway.calls)
	}
	if visible := gateway.calls - len(gateway.withdrawn); visible != 0 {
		t.Fatalf("%d messages visible at the end, want none", visible)
	}
	if retained := verbs.reminders.Pending(connectors.ReminderKey{Instance: "family-b", NoticeID: "notice-1"}); retained {
		t.Fatal("a withdrawal confirmed later is still pending in memory, want it dropped")
	}
}

func TestAReminderWhoseWithdrawalIsRefusedIsWithdrawnAtRestart(t *testing.T) {
	gateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	dir := t.TempDir()
	verbs := noticeVerbs(newOperatorPostLedger(dir))
	notice := contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	if _, err := verbs.reminders.Deliver(t.Context(), verbs.noticeBoard(operatorThrough(sessionOwning(gateway)), []string{"alpha"}, nil), "family-b", notice); err == nil {
		t.Fatal("deliverNotice: want the unconfirmed post reported")
	}
	restarted := newOperatorPostLedger(dir)
	if records, err := restarted.load(); err != nil || len(records) != 1 {
		t.Fatalf("ledger after the refusal = %v, %v, want the visible message recorded", records, err)
	}
	gateway.refuseWithdraw = false
	if _, err := restarted.withdrawLeft(t.Context(), []Deps{{Gateway: gateway}}, nil); err != nil {
		t.Fatalf("withdrawLeft: %v", err)
	}
	if !slices.Equal(gateway.withdrawn, []contracts.MessageID{"message-1"}) {
		t.Fatalf("withdrawn %v after the restart, want the refused message withdrawn", gateway.withdrawn)
	}
	if records, err := restarted.load(); err != nil || len(records) != 0 {
		t.Fatalf("ledger after the restart = %v, %v, want no entry left", records, err)
	}
}

func TestAReminderWhoseInstanceIsRemovedDropsItsPendingWithdrawal(t *testing.T) {
	gateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	verbs := noticeVerbs(newOperatorPostLedger(t.TempDir()))
	verbs.remover = fakeRemover{}
	slot := operatorThrough(sessionOwning(gateway))
	notice := contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	if _, err := verbs.reminders.Deliver(t.Context(), verbs.noticeBoard(slot, []string{"alpha"}, nil), "family-b", notice); err == nil {
		t.Fatal("deliverNotice: want the unconfirmed post reported")
	}
	gateway.refuseWithdraw = false
	if _, err := verbs.remove(t.Context(), contracts.Input{Rest: []string{"family-b"}}); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if retained := verbs.reminders.Pending(connectors.ReminderKey{Instance: "family-b", NoticeID: "notice-1"}); retained {
		t.Fatal("the instance was removed: its pending withdrawal is still kept in memory")
	}
	if !slices.Equal(gateway.withdrawn, []contracts.MessageID{"message-1"}) {
		t.Fatalf("withdrawn %v, want the message of the removed instance withdrawn", gateway.withdrawn)
	}
}

func TestAReminderWhoseNoticeVanishesIsWithdrawnAtTheNextPeriod(t *testing.T) {
	gateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	ledger := newOperatorPostLedger(t.TempDir())
	verbs := noticeVerbs(ledger)
	slot := operatorThrough(sessionOwning(gateway))
	notice := contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	if _, err := verbs.reminders.Deliver(t.Context(), verbs.noticeBoard(slot, []string{"alpha"}, nil), "family-b", notice); err == nil {
		t.Fatal("deliverNotice: want the unconfirmed post reported")
	}
	gateway.refuseWithdraw = false
	verbs.reminders.Retry(t.Context())
	if retained := verbs.reminders.Pending(connectors.ReminderKey{Instance: "family-b", NoticeID: "notice-1"}); retained {
		t.Fatal("the notice is gone and its withdrawal was confirmed: the entry is still kept in memory")
	}
	if !slices.Equal(gateway.withdrawn, []contracts.MessageID{"message-1"}) {
		t.Fatalf("withdrawn %v, want the message of the vanished notice withdrawn", gateway.withdrawn)
	}
	if records, err := ledger.load(); err != nil || len(records) != 0 {
		t.Fatalf("ledger = %v, %v, want no entry left", records, err)
	}
}

func TestAReminderWhoseWithdrawalIsRefusedAcrossARestartIsNotRepostedUntilItIsWithdrawn(t *testing.T) {
	gateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	dir := t.TempDir()
	notice := contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	before := noticeVerbs(newOperatorPostLedger(dir))
	if _, err := before.reminders.Deliver(t.Context(), before.noticeBoard(operatorThrough(sessionOwning(gateway)), []string{"alpha"}, nil), "family-b", notice); err == nil {
		t.Fatal("first run: want the unconfirmed post reported")
	}
	after := noticeVerbs(newOperatorPostLedger(dir))
	(&connectorHost{families: map[string]*connectorVerbs{noticeRunFamily: after}}).withdrawLeft(t.Context(), func() []Deps { return []Deps{{Gateway: gateway}} }, nil, nil)
	if !after.reminders.Pending(connectors.ReminderKey{Instance: "family-b", NoticeID: "notice-1"}) {
		t.Fatal("restart: the refused withdrawal is not kept as pending for its notice")
	}
	if _, err := after.reminders.Deliver(t.Context(), after.noticeBoard(operatorThrough(sessionOwning(gateway)), []string{"alpha"}, nil), "family-b", notice); !errors.Is(err, connectors.ErrWithdrawPending) {
		t.Fatalf("deliverNotice after restart = %v, want the pending withdrawal refusal", err)
	}
	if gateway.calls != 1 {
		t.Fatalf("posts = %d after restart with the withdrawal still refused, want no repost", gateway.calls)
	}
	gateway.refuseWithdraw = false
	gateway.err = nil
	retryPeriod(after, operatorThrough(sessionOwning(gateway)))
	if posted, err := after.reminders.Deliver(t.Context(), after.noticeBoard(operatorThrough(sessionOwning(gateway)), []string{"alpha"}, nil), "family-b", notice); err != nil || !posted {
		t.Fatalf("deliverNotice once withdrawn = %v, %v, want one repost", posted, err)
	}
	if gateway.calls != 2 {
		t.Fatalf("posts = %d, want exactly one repost once the withdrawal succeeds", gateway.calls)
	}
	if !slices.Equal(gateway.withdrawn, []contracts.MessageID{"message-1"}) {
		t.Fatalf("withdrawn %v, want the refused message withdrawn", gateway.withdrawn)
	}
	if records, err := after.ledger.load(); err != nil || len(records) != 0 {
		t.Fatalf("ledger = %v, %v, want no entry left", records, err)
	}
}

func TestASignInLinkReturnedWithAnErrorRefusesWithItsOwnCause(t *testing.T) {
	gateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post")}
	verbs := noticeVerbs(newOperatorPostLedger(t.TempDir()))
	verbs.notices = operatorThrough(sessionOwning(gateway))
	instance := connectors.Instance{Name: "bravo", Kind: "keyed"}
	err := verbs.runLinked(t.Context(), "alpha", instance, func(signInCtx context.Context, link func(notice contracts.Notice)) error {
		link(connectorSignInNotice("bravo", instance, "https://example.test/sign-in"))
		<-signInCtx.Done()
		return signInCtx.Err()
	})
	if !errors.Is(err, errLinkUnconfirmed) {
		t.Fatalf("runLinked = %v, want the unconfirmed sign in refusal", err)
	}
	if errors.Is(err, errConnectorSignInNowhere) {
		t.Fatalf("runLinked = %v, the refusal must not claim that no session reads the operator", err)
	}
	if !slices.Contains(gateway.withdrawn, "message-1") {
		t.Fatalf("withdrawn %v, want the link withdrawn with the refused sign in", gateway.withdrawn)
	}
}
