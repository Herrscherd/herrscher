package host

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint"
	"github.com/Herrscherd/herrscher/core/internal/deadline"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/otelexport"
)

var (
	errLinkUnrecorded  = localized.NewSentinel(clitext.HostFaultLinkUnrecorded, "the link was sent to the operator but its ledger entry could not be written")
	errLinkUnconfirmed = localized.NewSentinel(clitext.HostFaultConnectorSignInUnconfirmed, "a sign in link was posted with an error, so the sign in was cancelled: the link is withdrawn when the gateway allows it, but the operator may still see it")
)

type sessionTable struct {
	mu           sync.Mutex
	rebindMu     sync.Mutex
	transcriptTs func(name string) string
	onRegister   func(name string)
	m            map[string]*sessionDriver
	watchers     map[string]*sessionDriver
	claimed      map[string]bool
	starting     map[string]bool
	messages     *clitext.Messages

	checkpoints   checkpoint.Store
	persists      *inflight.Writes
	compaction    compactionPolicy
	store         *state.State
	quiet         noticeGate
	outboxRoot    string
	signIns       *signInWaits
	ledger        *operatorPostLedger
	recalls       *memory.Recalls
	keeper        *mcpregistry.Keeper
	relay         relayHub
	readAdmission func(ctx context.Context, session string) error
	salons        gatewaySalons
	followGate    sync.Mutex
	followLocks   map[string]*sync.Mutex
	routes        mentionResolver

	outboundMaxBytes int64
	fileSenders      map[string]contracts.FileSender
	gateways         []Deps
	telemetry        otelexport.Exporter

	tokens     map[string]string
	seedLeases map[string]seedLease

	journal *eventjournal.Journal

	notices *sessionNotices

	reviews *reviewloop.Loop

	relief dayRelief
}

func (t *sessionTable) percentOfSession(name string) int {
	if t.store != nil {
		if sess, ok := t.store.FindSession(name); ok {
			return t.compaction.percentFor(sess)
		}
	}
	return t.compaction.percent
}

func newSessionTable(messages *clitext.Messages, lang languageSource, store reviewStore) *sessionTable {
	table := &sessionTable{m: make(map[string]*sessionDriver), messages: messages, persists: newPersistWrites(ignoreOverrun), journal: eventjournal.New(time.Now()), notices: &sessionNotices{}, signIns: newSignInWaits()}
	table.reviews = newReviewLoop(messages, lang, store, table.Seed)
	table.relief = newDayRelief()
	return table
}

func sessionTableAfterRestart(messages *clitext.Messages, lang languageSource, store *state.State) (*sessionTable, error) {
	if _, err := store.FailRunningAgentReviews(); err != nil {
		return nil, err
	}
	sessions := newSessionTable(messages, lang, store)
	store.SetSessionLiveness(sessions.runLoopHeld)
	return sessions, nil
}

func (t *sessionTable) oneShotPersists() *inflight.Writes {
	return t.persists.Child()
}

func (t *sessionTable) register(name string, driver *sessionDriver) {
	t.mu.Lock()
	driver.quiet = t.quiet
	t.m[name] = driver
	onRegister := t.onRegister
	t.mu.Unlock()
	if onRegister != nil {
		onRegister(name)
	}
}

func (t *sessionTable) Rebind(store sessionFinder, name string) bool {
	t.rebindMu.Lock()
	defer t.rebindMu.Unlock()
	t.mu.Lock()
	driver, live := t.m[name]
	gateways := t.gateways
	t.mu.Unlock()
	if !live {
		return false
	}
	sess, ok := store.FindSession(name)
	if !ok {
		return false
	}
	driver.bind(boundGateways(gateways, sess.BoundGateways()), sess.NotifyLevels, sess.Salons)
	return true
}

func (t *sessionTable) unregister(name string, driver *sessionDriver) {
	t.mu.Lock()
	if t.m[name] == driver {
		delete(t.m, name)
		delete(t.tokens, name)
	}
	t.mu.Unlock()
}

func (t *sessionTable) retire(name string, driver *sessionDriver, stop context.CancelFunc, done <-chan struct{}) {
	stop()
	<-done
	t.unregister(name, driver)
}

func (t *sessionTable) lookup(name string) *sessionDriver {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.m[name]
}

func (t *sessionTable) runLoopHeld(name string) bool {
	return t.lookup(name) != nil
}

func (t *sessionTable) observe(name string, driver *sessionDriver) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.watchers == nil {
		t.watchers = make(map[string]*sessionDriver)
	}
	t.watchers[name] = driver
}

func (t *sessionTable) renewLease(session string) {
	if t == nil {
		return
	}
	t.relay.renewSession(session)
}

func (t *sessionTable) recallLedger() *memory.Recalls {
	if t == nil {
		return nil
	}
	return t.recalls
}

func (t *sessionTable) forget(name string, driver *sessionDriver) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.watchers[name] == driver {
		delete(t.watchers, name)
	}
}

func (t *sessionTable) approvalDriver(name string) *sessionDriver {
	t.mu.Lock()
	defer t.mu.Unlock()
	if driver := t.m[name]; driver != nil {
		return driver
	}
	return t.watchers[name]
}

func (t *sessionTable) claimIdle(session string) (func(), bool) {
	driver := t.lookup(session)
	if driver == nil {
		return func() {}, true
	}
	if driver.queue.pending() > 0 || !driver.claimTurn() {
		return nil, false
	}
	return driver.releaseClaim, true
}

func (t *sessionTable) pick(session, value string) bool {
	driver := t.lookup(session)
	if driver == nil {
		return false
	}
	return driver.Pick(value)
}

func (t *sessionTable) claimTurnSlot(session string) (func(), bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.claimed[session] || t.starting[session] {
		return nil, false
	}
	driver := t.m[session]
	if driver != nil && !driver.claimTurn() {
		return nil, false
	}
	t.claimed = setFlag(t.claimed, session, true)
	return func() {
		if driver != nil {
			driver.releaseClaim()
		}
		t.clearClaim(session)
	}, true
}

func (t *sessionTable) beginStart(session string) (func(), bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.claimed[session] || t.starting[session] {
		return nil, false
	}
	t.starting = setFlag(t.starting, session, true)
	return func() { t.clearStart(session) }, true
}

func (t *sessionTable) clearClaim(session string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.claimed = setFlag(t.claimed, session, false)
}

func (t *sessionTable) clearStart(session string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.starting = setFlag(t.starting, session, false)
}

func setFlag(flags map[string]bool, session string, held bool) map[string]bool {
	if !held {
		delete(flags, session)
		return flags
	}
	if flags == nil {
		flags = make(map[string]bool)
	}
	flags[session] = true
	return flags
}

func (t *sessionTable) Interrupt(session string) bool {
	driver := t.lookup(session)
	if driver == nil {
		return false
	}
	driver.Interrupt()
	return true
}

func (t *sessionTable) Seed(session, task string) bool {
	return t.SeedFrom(session, task, handoffSender{})
}

func (t *sessionTable) SeedFrom(session, task string, sender handoffSender) bool {
	driver := t.lookup(session)
	if driver == nil {
		return false
	}
	return driver.SeedFrom(task, sender)
}

func (t *sessionTable) SeedAttempt(session, task string, sender handoffSender) bool {
	driver := t.lookup(session)
	if driver == nil {
		return false
	}
	return driver.SeedAttempt(task, sender)
}

func (t *sessionTable) RefuseSeed(session, task string, sender handoffSender) {
	if driver := t.lookup(session); driver != nil {
		driver.RefuseSeed(task, sender)
	}
}

func (t *sessionTable) postponeResume(session string) {
	driver := t.lookup(session)
	if driver == nil {
		return
	}
	driver.tapEvent(driver.stamp(contracts.Event{T: eventwire.EventStatus, Text: driver.hostText(clitext.ResumePostponed, map[string]any{clitext.ParamName: session})}))
}

func (t *sessionTable) attemptSeeder() func(name, task string) bool {
	return func(name, task string) bool { return t.SeedAttempt(name, task, handoffSender{}) }
}

func (t *sessionTable) refuser() func(name, task string) {
	return func(name, task string) { t.RefuseSeed(name, task, handoffSender{}) }
}

func (t *sessionTable) Notify(ctx context.Context, session string, notice contracts.Notice) bool {
	t.notices.Announce(session, notice)
	driver := t.lookup(session)
	if driver == nil {
		return false
	}
	driver.tellAllGateways(ctx, notice)
	return true
}

func (t *sessionTable) reachesOperator(session string) bool {
	driver := t.lookup(session)
	return driver != nil && driver.postsForOperator()
}

func (t *sessionTable) postToOperator(ctx context.Context, session string, notice contracts.Notice, abandon abandonedWait, ledger *operatorPostLedger) (func(context.Context) bool, bool, error) {
	driver := t.lookup(session)
	if driver == nil {
		return func(context.Context) bool { return true }, false, nil
	}
	targets := driver.operatorTargets()
	reserved, err := ledger.reserve(pendingRecordsOf(targets, abandon))
	if err != nil {
		slog.Warn("the link for the operator was not posted: its ledger refused the reservation", "err", err)
		return func(context.Context) bool { return true }, false, nil
	}
	posts, landed, held := driver.postForOperator(ctx, notice, abandon, targets)
	var unrecorded error
	if err := ledger.settle(reserved, posts); err != nil && len(posts) > 0 {
		slog.Warn("the ledger of the posts for the operator was not updated", "err", err)
		unrecorded = errLinkUnrecorded
	} else if err != nil {
		slog.Warn("the ledger of the posts for the operator was not updated", "err", err)
	}
	remaining := posts
	withdraw := func(withdrawCtx context.Context) bool {
		remaining = withdrawOperatorPosts(withdrawCtx, driver, ledger, remaining)
		if len(remaining) == 0 {
			return true
		}
		if err := ledger.keepVisible(remaining); err != nil {
			slog.Warn("the posts for the operator that stay visible were not recorded", "err", err)
		}
		if err := ledger.disarm(remaining); err != nil {
			slog.Warn("the abandon of the posts for the operator left by a resumed wait was not cleared", "err", err)
		}
		return false
	}
	var unconfirmed error
	if !landed && len(posts) > 0 {
		unconfirmed = errLinkUnconfirmed
	}
	return withdraw, landed, errors.Join(unrecorded, unconfirmed, held)
}

func withdrawOperatorPosts(ctx context.Context, driver *sessionDriver, ledger *operatorPostLedger, posts []operatorPost) []operatorPost {
	var withdrawn, left []operatorPost
	for _, post := range posts {
		if len(driver.withdrawForOperator(ctx, []operatorPost{post})) > 0 {
			withdrawn = append(withdrawn, post)
		} else {
			left = append(left, post)
		}
	}
	if err := ledger.forget(withdrawn); err != nil {
		slog.Warn("the ledger of the posts for the operator was not updated", "err", err)
	}
	return left
}

func pendingRecordsOf(targets []operatorTarget, abandon abandonedWait) []operatorPostRecord {
	pending := make([]operatorPostRecord, 0, len(targets))
	for _, target := range targets {
		pending = append(pending, operatorPostRecord{Gateway: target.conv.Gateway, Conversation: target.conv.ID, Abandon: abandon})
	}
	return pending
}

func (t *sessionTable) remindApproval(ctx context.Context, session, approvalID string) {
	if driver := t.approvalDriver(session); driver != nil {
		driver.remindApproval(ctx, approvalID)
	}
}

func (t *sessionTable) tellGateways(ctx context.Context, session string, notice contracts.Notice) {
	if driver := t.lookup(session); driver != nil {
		driver.tellAllGateways(ctx, notice)
	}
}

func (t *sessionTable) relayToGateways(ctx context.Context, session string, event contracts.Event) {
	if driver := t.lookup(session); driver != nil {
		driver.relayToGateways(ctx, event)
	}
}

func (t *sessionTable) tellGatewaysRecorded(ctx context.Context, session string, notice contracts.Notice, abandon abandonedWait, ledger *operatorPostLedger) func(context.Context) {
	driver := t.lookup(session)
	if driver == nil {
		return func(context.Context) {}
	}
	if abandon.Code == 0 {
		driver.tellAllGateways(ctx, notice)
		return func(context.Context) {}
	}
	gateways := driver.noticeGateways()
	reserved, err := ledger.reserve(driver.gatewayRecords(gateways, abandon))
	if err != nil {
		slog.Warn("the notice for the gateways was not recorded: its ledger refused the reservation", "err", err)
		driver.tellAllGateways(ctx, notice)
		return func(context.Context) {}
	}
	var posts []operatorPost
	recorded := make(chan struct{})
	go func() {
		defer close(recorded)
		postCtx, cancel := context.WithTimeout(ctx, noticeTimeout)
		defer cancel()
		posts = driver.postRecordedToGateways(postCtx, gateways, notice, abandon)
		if err := ledger.settle(reserved, posts); err != nil {
			slog.Warn("the ledger of the posts for the gateways was not updated", "err", err)
		}
	}()
	return func(forgetCtx context.Context) {
		deadline.Within(forgetCtx, func() {
			<-recorded
			if err := ledger.forget(posts); err != nil {
				slog.Warn("the ledger of the posts for the gateways was not cleared", "err", err)
			}
		})
	}
}

func (t *sessionTable) Submit(ctx context.Context, session string, inbound contracts.Inbound) error {
	return t.SubmitFrom(ctx, session, inbound, exchange{})
}

func (t *sessionTable) SubmitFrom(ctx context.Context, session string, inbound contracts.Inbound, sent exchange) error {
	driver := t.lookup(session)
	if driver == nil {
		return &NotFoundError{Kind: liveSessionKind, Name: session}
	}
	return driver.submit(ctx, inbound, sent)
}

func (t *sessionTable) admitRead(ctx context.Context, session string) error {
	if t.readAdmission == nil {
		return &accessDeniedError{}
	}
	return t.readAdmission(ctx, session)
}
