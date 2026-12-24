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
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

type refuseWithdrawalsUntilAllowed struct {
	contracts.Gateway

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

func startNotifyLoop(t *testing.T, notices *noticeSlot, ledger *operatorPostLedger, notify func() []contracts.OperatorNotice) *connectorVerbs {
	t.Helper()
	fake := connectorstest.New(t, noticeRunFamily)
	fake.SetNotify(5*time.Millisecond, func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) ([]contracts.OperatorNotice, error) {
		return notify(), nil
	})
	catalog := connectors.Open(filepath.Join(t.TempDir(), "drives"), noticeRunFamily)
	if err := catalog.Add(t.Context(), connectors.Instance{Name: "bravo", Kind: connectorstest.KindKeyed}, map[string]string{"secret": "topsecret"}, "secret"); err != nil {
		t.Fatalf("Add: %v", err)
	}
	verbs := &connectorVerbs{
		reminders: connectors.NewReminders(),
		family:    noticeRunFamily,
		service:   connectors.NewService(catalog, fake.Connector()),
		hosts:     clitext.NewMessages(),
		lang:      func() i18n.Language { return i18n.English },
		notices:   notices,
		ledger:    ledger,
	}
	host := &connectorHost{families: map[string]*connectorVerbs{noticeRunFamily: verbs}}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		host.runNotifies(ctx, slog.New(slog.DiscardHandler), notices, func() []string { return []string{"alpha"} }, func() []Deps { return nil })
	}()
	t.Cleanup(func() {
		stop()
		<-done
	})
	return verbs
}

func TestAWithdrawalRefusedOnceIsRetriedByThePeriodicLoopOfTheStart(t *testing.T) {
	gateway := &refuseWithdrawalsUntilAllowed{changed: make(chan struct{}, 1), withdrawn: make(chan contracts.MessageID, 1)}
	notified := false
	startNotifyLoop(t, operatorThrough(sessionOwning(gateway)), newOperatorPostLedger(t.TempDir()), func() []contracts.OperatorNotice {
		if notified {
			return nil
		}
		notified = true
		return []contracts.OperatorNotice{{ID: "notice-1", Key: "fake.notice.due"}}
	})
	awaitSignal(t, gateway.changed, "the gateway refuses the withdrawal before it is allowed", gateway.refusedAtLeastOnce)
	gateway.allow()
	select {
	case msg := <-gateway.withdrawn:
		if msg != "message-1" {
			t.Fatalf("withdrawn %q, want message-1", msg)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the refused withdrawal was never retried by the periodic loop of the start")
	}
}

func TestAReminderWhoseGatewayIsAbsentAtRestartIsWithdrawnOnceItReturns(t *testing.T) {
	gateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	dir := t.TempDir()
	notice := contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	key := connectors.ReminderKey{Instance: "family-b", NoticeID: "notice-1"}
	before := noticeVerbs(newOperatorPostLedger(dir))
	if _, err := before.reminders.Deliver(t.Context(), before.noticeBoard(operatorThrough(sessionOwning(gateway)), []string{"alpha"}, nil), "family-b", notice); err == nil {
		t.Fatal("first run: want the unconfirmed post reported")
	}
	var gateways []Deps
	after := noticeVerbs(newOperatorPostLedger(dir))
	(&connectorHost{families: map[string]*connectorVerbs{noticeRunFamily: after}}).withdrawLeft(t.Context(), func() []Deps { return gateways }, nil, nil)
	if !after.reminders.Pending(key) {
		t.Fatal("restart without the gateway: the refused withdrawal is not kept as pending")
	}
	if _, err := after.reminders.Deliver(t.Context(), after.noticeBoard(operatorThrough(sessionOwning(gateway)), []string{"alpha"}, nil), "family-b", notice); !errors.Is(err, connectors.ErrWithdrawPending) {
		t.Fatalf("deliverNotice with the gateway absent = %v, want the pending withdrawal refusal", err)
	}
	if gateway.calls != 1 {
		t.Fatalf("posts = %d with the gateway absent, want no repost", gateway.calls)
	}
	gateways = []Deps{{Gateway: gateway}}
	gateway.refuseWithdraw = false
	after.reminders.Retry(t.Context())
	if after.reminders.Pending(key) {
		t.Fatal("the gateway returned: the next period did not withdraw the message")
	}
	if !slices.Equal(gateway.withdrawn, []contracts.MessageID{"message-1"}) {
		t.Fatalf("withdrawn %v, want the message withdrawn once the gateway returned", gateway.withdrawn)
	}
	gateway.err = nil
	if posted, err := after.reminders.Deliver(t.Context(), after.noticeBoard(operatorThrough(sessionOwning(gateway)), []string{"alpha"}, nil), "family-b", notice); err != nil || !posted {
		t.Fatalf("deliverNotice once withdrawn = %v, %v, want one repost", posted, err)
	}
	if gateway.calls != 2 {
		t.Fatalf("posts = %d, want exactly one repost", gateway.calls)
	}
}

func TestAReminderWhoseWithdrawalIsRefusedIndefinitelyLeavesOneMessageAndWarnsOnce(t *testing.T) {
	gateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	verbs := noticeVerbs(newOperatorPostLedger(t.TempDir()))
	notices := operatorThrough(sessionOwning(gateway))
	warnings := 0
	notices.bind(func(_ string, notice contracts.Notice) {
		if notice.Code == contracts.CodeConnectorWithdrawStuck {
			warnings++
		}
	})
	notice := contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	for period := range 10 {
		retryPeriod(verbs, notices)
		if _, err := verbs.reminders.Deliver(t.Context(), verbs.noticeBoard(notices, []string{"alpha"}, nil), "family-b", notice); err == nil {
			t.Fatalf("period %d: want the notice held back while its withdrawal is refused", period)
		}
	}
	if gateway.calls != 1 {
		t.Fatalf("posts = %d, want the one visible message and no repost", gateway.calls)
	}
	if warnings != 1 {
		t.Fatalf("operator warnings = %d, want exactly one", warnings)
	}
}

func TestAReminderWhoseWithdrawalSucceedsAfterTheWarningIsRepostedOnce(t *testing.T) {
	gateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	verbs := noticeVerbs(newOperatorPostLedger(t.TempDir()))
	notices := operatorThrough(sessionOwning(gateway))
	warnings := 0
	notices.bind(func(_ string, notice contracts.Notice) {
		if notice.Code == contracts.CodeConnectorWithdrawStuck {
			warnings++
		}
	})
	notice := contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	for period := range 3 {
		retryPeriod(verbs, notices)
		if _, err := verbs.reminders.Deliver(t.Context(), verbs.noticeBoard(notices, []string{"alpha"}, nil), "family-b", notice); err == nil {
			t.Fatalf("period %d: want the notice held back while its withdrawal is refused", period)
		}
	}
	gateway.refuseWithdraw = false
	gateway.err = nil
	retryPeriod(verbs, notices)
	if posted, err := verbs.reminders.Deliver(t.Context(), verbs.noticeBoard(notices, []string{"alpha"}, nil), "family-b", notice); err != nil || !posted {
		t.Fatalf("deliverNotice once the withdrawal succeeds = %v, %v, want one repost", posted, err)
	}
	if gateway.calls != 2 {
		t.Fatalf("posts = %d, want exactly one repost", gateway.calls)
	}
	if !slices.Equal(gateway.withdrawn, []contracts.MessageID{"message-1"}) {
		t.Fatalf("withdrawn %v, want the refused message withdrawn", gateway.withdrawn)
	}
	if warnings != 1 {
		t.Fatalf("operator warnings = %d, want exactly one", warnings)
	}
	if verbs.reminders.Pending(connectors.ReminderKey{Instance: "family-b", NoticeID: "notice-1"}) {
		t.Fatal("the withdrawal succeeded: its entry is still kept in memory")
	}
}

func TestAWithdrawalBlockedInTheRetryLoopDoesNotHoldUpAnotherNotice(t *testing.T) {
	verbs := noticeVerbs(newOperatorPostLedger(t.TempDir()))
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
		posted, err := verbs.reminders.Deliver(t.Context(), verbs.noticeBoard(operatorReaching("alpha"), []string{"alpha"}, nil), "family-b", contracts.OperatorNotice{ID: "notice-2", Key: "fake.notice.due"})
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
	contracts.Gateway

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
	return fmt.Errorf("the message was deleted by hand: %w", contracts.ErrMessageAbsent)
}

func TestAReminderWhoseMessageIsAlreadyGoneIsUnblockedAndRepostedOnce(t *testing.T) {
	gateway := &absentAfterRefusals{err: errors.New("the gateway refused the post"), refusalsLeft: 6}
	verbs := noticeVerbs(newOperatorPostLedger(t.TempDir()))
	notices := operatorThrough(sessionOwning(gateway))
	warnings := 0
	notices.bind(func(_ string, notice contracts.Notice) {
		if notice.Code == contracts.CodeConnectorWithdrawStuck {
			warnings++
		}
	})
	notice := contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	if _, err := verbs.reminders.Deliver(t.Context(), verbs.noticeBoard(notices, []string{"alpha"}, nil), "family-b", notice); err == nil {
		t.Fatal("first post: want the unconfirmed post reported")
	}
	gateway.err = nil
	reposted := false
	for range 10 {
		retryPeriod(verbs, notices)
		posted, err := verbs.reminders.Deliver(t.Context(), verbs.noticeBoard(notices, []string{"alpha"}, nil), "family-b", notice)
		if posted && err == nil {
			reposted = true
			break
		}
	}
	if !reposted {
		t.Fatal("the message was already gone but the reminder was never reposted")
	}
	if gateway.posts != 2 {
		t.Fatalf("posts = %d, want the first post and exactly one repost", gateway.posts)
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
	gateway := &privateErrorGateway{id: "message-1", err: errors.New("the gateway refused the post"), refuseWithdraw: true}
	notice := contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	key := connectors.ReminderKey{Instance: "family-b", NoticeID: "notice-1"}
	before := noticeVerbs(newOperatorPostLedger(dir))
	if _, err := before.reminders.Deliver(t.Context(), before.noticeBoard(operatorThrough(sessionOwning(gateway)), []string{"alpha"}, nil), "family-b", notice); err == nil {
		t.Fatal("first run: want the unconfirmed post reported")
	}
	gone := &absentAfterRefusals{}
	after := noticeVerbs(newOperatorPostLedger(dir))
	(&connectorHost{families: map[string]*connectorVerbs{noticeRunFamily: after}}).withdrawLeft(t.Context(), func() []Deps { return []Deps{{Gateway: gone}} }, nil, nil)
	if after.reminders.Pending(key) {
		t.Fatal("restart: the message is already gone but its withdrawal is kept as pending")
	}
	if left, err := newOperatorPostLedger(dir).load(); err != nil || len(left) != 0 {
		t.Fatalf("ledger = %+v, err %v, want the absent message forgotten", left, err)
	}
	gateway.err = nil
	if posted, err := after.reminders.Deliver(t.Context(), after.noticeBoard(operatorThrough(sessionOwning(gateway)), []string{"alpha"}, nil), "family-b", notice); err != nil || !posted {
		t.Fatalf("deliverNotice after the restart = %v, %v, want one repost", posted, err)
	}
	if gateway.calls != 2 {
		t.Fatalf("posts = %d, want the first post and exactly one repost", gateway.calls)
	}
}

func retryPeriod(verbs *connectorVerbs, notices *noticeSlot) {
	for _, instance := range verbs.reminders.Retry(context.Background()) {
		verbs.warnStuck(notices, []string{"alpha"}, instance)
	}
}

func TestAPendingNoticeReturnedByTheConnectorDoesNotRunItsBlockedWithdrawalInline(t *testing.T) {
	verbs := noticeVerbs(newOperatorPostLedger(t.TempDir()))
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
		_, err := verbs.reminders.Deliver(t.Context(), verbs.noticeBoard(operatorReaching("alpha"), []string{"alpha"}, nil), "family-b", contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"})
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
