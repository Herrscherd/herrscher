package host

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
)

type refuseWithdrawalsUntilAllowed struct {
	gateway.Gateway

	mu        sync.Mutex
	allowed   bool
	refusals  int
	changed   chan struct{}
	withdrawn chan contracts.MessageID
}

func (g *refuseWithdrawalsUntilAllowed) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: "chat"}
}

func (g *refuseWithdrawalsUntilAllowed) PostNoticeForOperator(context.Context, contracts.Conversation, i18n.Language, contracts.Notice) (contracts.MessageID, error) {
	return "message-1", errors.New("the gateway refused the post")
}

func (g *refuseWithdrawalsUntilAllowed) WithdrawForOperator(_ context.Context, _ contracts.Conversation, msg contracts.MessageID) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.allowed {
		g.refusals++
		select {
		case g.changed <- struct{}{}:
		default:
		}
		return errors.New("the gateway refused the withdrawal")
	}
	select {
	case g.withdrawn <- msg:
	default:
	}
	return nil
}

func (g *refuseWithdrawalsUntilAllowed) allow() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.allowed = true
}

func (g *refuseWithdrawalsUntilAllowed) refusedAtLeastOnce() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.refusals > 0
}

func startNotifyLoop(t *testing.T, line operatorLine, ledger *operatorpost.Ledger, notify func() []connector.OperatorNotice) {
	t.Helper()
	fake := connectorstest.New(t, noticeRunFamily)
	fake.SetNotify(5*time.Millisecond, func(context.Context, connector.Config, connector.Secrets) ([]connector.OperatorNotice, error) {
		return notify(), nil
	})
	catalog := connectors.Open(filepath.Join(t.TempDir(), "drives"), noticeRunFamily)
	if err := catalog.Add(t.Context(), connectors.Instance{Name: "bravo", Kind: connectorstest.KindKeyed}, map[string]string{"secret": "topsecret"}, "secret"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	families := familiesOf(remindingOver(connectors.NewService(catalog, fake.Connector()), ledger, line))
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		families.RunNotifies(ctx, slog.New(slog.DiscardHandler), func() []gateway.Gateway { return nil })
	}()
	t.Cleanup(func() {
		stop()
		<-done
	})
}

func TestAWithdrawalRefusedOnceIsRetriedByThePeriodicLoopOfTheStart(t *testing.T) {
	chatGateway := &refuseWithdrawalsUntilAllowed{changed: make(chan struct{}, 1), withdrawn: make(chan contracts.MessageID, 1)}
	notified := false
	startNotifyLoop(t, operatorThrough(sessionOwning(chatGateway)), operatorLedgerIn(t.TempDir()), func() []connector.OperatorNotice {
		if notified {
			return nil
		}
		notified = true
		return []connector.OperatorNotice{{ID: "notice-1", Key: "fake.notice.due"}}
	})
	awaitSignal(t, chatGateway.changed, "the gateway refuses the withdrawal before it is allowed", chatGateway.refusedAtLeastOnce)
	chatGateway.allow()
	select {
	case msg := <-chatGateway.withdrawn:
		if msg != "message-1" {
			t.Fatalf("withdrawn %q, want message-1", msg)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the refused withdrawal was never retried by the periodic loop of the start")
	}
}

func TestAReminderWhoseGatewayIsAbsentAtRestartIsWithdrawnOnceItReturns(t *testing.T) {
	chatGateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	dir := t.TempDir()
	notice := connector.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	key := connectors.ReminderKey{Instance: "family-b", NoticeID: "notice-1"}
	before := remindingFamily(t, operatorLedgerIn(dir), operatorThrough(sessionOwning(chatGateway)))
	if _, err := before.Deliver(t.Context(), nil, "family-b", notice); err == nil {
		t.Fatal("first run: want the unconfirmed post reported")
	}
	var gateways []Deps
	after := remindingFamily(t, operatorLedgerIn(dir), operatorThrough(sessionOwning(chatGateway)))
	familiesOf(after).WithdrawLeft(t.Context(), currentGateways(func() []Deps { return gateways }))
	if !after.reminders.Pending(key) {
		t.Fatal("restart without the gateway: the refused withdrawal is not kept as pending")
	}
	if _, err := after.Deliver(t.Context(), nil, "family-b", notice); !errors.Is(err, connectors.ErrWithdrawPending) {
		t.Fatalf("deliverNotice with the gateway absent = %v, want the pending withdrawal refusal", err)
	}
	if chatGateway.calls != 1 {
		t.Fatalf("posts = %d with the gateway absent, want no repost", chatGateway.calls)
	}
	gateways = []Deps{{Gateway: chatGateway}}
	chatGateway.refuseWithdraw = false
	after.reminders.Retry(t.Context())
	if after.reminders.Pending(key) {
		t.Fatal("the gateway returned: the next period did not withdraw the message")
	}
	if !slices.Equal(chatGateway.withdrawn, []contracts.MessageID{"message-1"}) {
		t.Fatalf("withdrawn %v, want the message withdrawn once the gateway returned", chatGateway.withdrawn)
	}
	chatGateway.err = nil
	if posted, err := after.Deliver(t.Context(), nil, "family-b", notice); err != nil || !posted {
		t.Fatalf("deliverNotice once withdrawn = %v, %v, want one repost", posted, err)
	}
	if chatGateway.calls != 2 {
		t.Fatalf("posts = %d, want exactly one repost", chatGateway.calls)
	}
}

func TestAReminderWhoseWithdrawalIsRefusedIndefinitelyLeavesOneMessageAndWarnsOnce(t *testing.T) {
	chatGateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	table := sessionOwning(chatGateway)
	verbs := remindingFamily(t, operatorLedgerIn(t.TempDir()), operatorThrough(table))
	warnings := 0
	table.notices = noticesHeard(func(notice contracts.Notice) {
		if notice.Code == contracts.CodeConnectorWithdrawStuck {
			warnings++
		}
	})
	notice := connector.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	for period := range 10 {
		verbs.RetryWithdrawals(t.Context())
		if _, err := verbs.Deliver(t.Context(), nil, "family-b", notice); err == nil {
			t.Fatalf("period %d: want the notice held back while its withdrawal is refused", period)
		}
	}
	if chatGateway.calls != 1 {
		t.Fatalf("posts = %d, want the one visible message and no repost", chatGateway.calls)
	}
	if warnings != 1 {
		t.Fatalf("operator warnings = %d, want exactly one", warnings)
	}
}

func TestAReminderWhoseWithdrawalSucceedsAfterTheWarningIsRepostedOnce(t *testing.T) {
	chatGateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	table := sessionOwning(chatGateway)
	verbs := remindingFamily(t, operatorLedgerIn(t.TempDir()), operatorThrough(table))
	warnings := 0
	table.notices = noticesHeard(func(notice contracts.Notice) {
		if notice.Code == contracts.CodeConnectorWithdrawStuck {
			warnings++
		}
	})
	notice := connector.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	for period := range 3 {
		verbs.RetryWithdrawals(t.Context())
		if _, err := verbs.Deliver(t.Context(), nil, "family-b", notice); err == nil {
			t.Fatalf("period %d: want the notice held back while its withdrawal is refused", period)
		}
	}
	chatGateway.refuseWithdraw = false
	chatGateway.err = nil
	verbs.RetryWithdrawals(t.Context())
	if posted, err := verbs.Deliver(t.Context(), nil, "family-b", notice); err != nil || !posted {
		t.Fatalf("deliverNotice once the withdrawal succeeds = %v, %v, want one repost", posted, err)
	}
	if chatGateway.calls != 2 {
		t.Fatalf("posts = %d, want exactly one repost", chatGateway.calls)
	}
	if !slices.Equal(chatGateway.withdrawn, []contracts.MessageID{"message-1"}) {
		t.Fatalf("withdrawn %v, want the refused message withdrawn", chatGateway.withdrawn)
	}
	if warnings != 1 {
		t.Fatalf("operator warnings = %d, want exactly one", warnings)
	}
	if verbs.reminders.Pending(connectors.ReminderKey{Instance: "family-b", NoticeID: "notice-1"}) {
		t.Fatal("the withdrawal succeeded: its entry is still kept in memory")
	}
}

func TestAWithdrawalBlockedInTheRetryLoopDoesNotHoldUpAnotherNotice(t *testing.T) {
	verbs := remindingFamily(t, operatorLedgerIn(t.TempDir()), operatorReaching("alpha"))
	entered := make(chan struct{})
	release := make(chan struct{})
	releaseOnce := sync.OnceFunc(func() { close(release) })
	defer releaseOnce()
	verbs.reminders.Retain(connectors.ReminderKey{Instance: "family-b", NoticeID: "notice-1"}, func(context.Context) bool {
		close(entered)
		<-release
		return true
	})
	retried := make(chan struct{})
	go func() {
		defer close(retried)
		verbs.reminders.Retry(t.Context())
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the blocked withdrawal was never started")
	}
	delivered := make(chan bool, 1)
	go func() {
		posted, err := verbs.Deliver(t.Context(), nil, "family-b", connector.OperatorNotice{ID: "notice-2", Key: "fake.notice.due"})
		delivered <- posted && err == nil
	}()
	select {
	case posted := <-delivered:
		if !posted {
			t.Fatal("notice-2 was not posted")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a blocked withdrawal held up a concurrent notice of the same family")
	}
	releaseOnce()
	<-retried
}

type absentAfterRefusals struct {
	gateway.Gateway

	err           error
	refusalsLeft  int
	posts         int
	withdrawCalls int
}

func (g *absentAfterRefusals) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: "chat"}
}

func (g *absentAfterRefusals) PostNoticeForOperator(context.Context, contracts.Conversation, i18n.Language, contracts.Notice) (contracts.MessageID, error) {
	g.posts++
	return "message-1", g.err
}

func (g *absentAfterRefusals) WithdrawForOperator(context.Context, contracts.Conversation, contracts.MessageID) error {
	g.withdrawCalls++
	if g.refusalsLeft > 0 {
		g.refusalsLeft--
		return errors.New("the gateway refused the withdrawal")
	}
	return fmt.Errorf("the message was deleted by hand: %w", gateway.ErrMessageAbsent)
}

func TestAReminderWhoseMessageIsAlreadyGoneIsUnblockedAndRepostedOnce(t *testing.T) {
	chatGateway := &absentAfterRefusals{err: errors.New("the gateway refused the post"), refusalsLeft: 6}
	table := sessionOwning(chatGateway)
	verbs := remindingFamily(t, operatorLedgerIn(t.TempDir()), operatorThrough(table))
	warnings := 0
	table.notices = noticesHeard(func(notice contracts.Notice) {
		if notice.Code == contracts.CodeConnectorWithdrawStuck {
			warnings++
		}
	})
	notice := connector.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	if _, err := verbs.Deliver(t.Context(), nil, "family-b", notice); err == nil {
		t.Fatal("first post: want the unconfirmed post reported")
	}
	chatGateway.err = nil
	reposted := false
	for range 10 {
		verbs.RetryWithdrawals(t.Context())
		posted, err := verbs.Deliver(t.Context(), nil, "family-b", notice)
		if posted && err == nil {
			reposted = true
			break
		}
	}
	if !reposted {
		t.Fatal("the message was already gone but the reminder was never reposted")
	}
	if chatGateway.posts != 2 {
		t.Fatalf("posts = %d, want the first post and exactly one repost", chatGateway.posts)
	}
	if warnings != 1 {
		t.Fatalf("operator warnings = %d, want exactly one", warnings)
	}
	if verbs.reminders.Pending(connectors.ReminderKey{Instance: "family-b", NoticeID: "notice-1"}) {
		t.Fatal("the message is absent: its entry is still kept in memory")
	}
}

func TestAReminderLeftAtRestartWhoseMessageIsAlreadyGoneIsForgottenAndRepostedOnce(t *testing.T) {
	dir := t.TempDir()
	chatGateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	notice := connector.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	key := connectors.ReminderKey{Instance: "family-b", NoticeID: "notice-1"}
	before := remindingFamily(t, operatorLedgerIn(dir), operatorThrough(sessionOwning(chatGateway)))
	if _, err := before.Deliver(t.Context(), nil, "family-b", notice); err == nil {
		t.Fatal("first run: want the unconfirmed post reported")
	}
	gone := &absentAfterRefusals{}
	after := remindingFamily(t, operatorLedgerIn(dir), operatorThrough(sessionOwning(chatGateway)))
	familiesOf(after).WithdrawLeft(t.Context(), currentGateways(func() []Deps { return []Deps{{Gateway: gone}} }))
	if after.reminders.Pending(key) {
		t.Fatal("restart: the message is already gone but its withdrawal is kept as pending")
	}
	if left := notedPosts(t, dir); len(left) != 0 {
		t.Fatalf("ledger = %+v, want the absent message forgotten", left)
	}
	chatGateway.err = nil
	if posted, err := after.Deliver(t.Context(), nil, "family-b", notice); err != nil || !posted {
		t.Fatalf("deliverNotice after the restart = %v, %v, want one repost", posted, err)
	}
	if chatGateway.calls != 2 {
		t.Fatalf("posts = %d, want the first post and exactly one repost", chatGateway.calls)
	}
}

func TestAPendingNoticeReturnedByTheConnectorDoesNotRunItsBlockedWithdrawalInline(t *testing.T) {
	verbs := remindingFamily(t, operatorLedgerIn(t.TempDir()), operatorReaching("alpha"))
	key := connectors.ReminderKey{Instance: "family-b", NoticeID: "notice-1"}
	called := make(chan struct{}, 1)
	release := make(chan struct{})
	releaseOnce := sync.OnceFunc(func() { close(release) })
	defer releaseOnce()
	verbs.reminders.Retain(key, func(context.Context) bool {
		called <- struct{}{}
		<-release
		return true
	})
	result := make(chan error, 1)
	go func() {
		_, err := verbs.Deliver(t.Context(), nil, "family-b", connector.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"})
		result <- err
	}()
	select {
	case err := <-result:
		if !errors.Is(err, connectors.ErrWithdrawPending) {
			t.Fatalf("deliverNotice = %v, want the pending withdrawal refusal", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("deliverNotice waited on the blocked withdrawal of its own notice")
	}
	if len(called) != 0 {
		t.Fatal("deliverNotice ran the withdrawal of a pending notice")
	}
	releaseOnce()
}
