package host

import (
	"context"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/otelexport"
)

type sessionTable struct {
	mu           sync.Mutex
	rebindMu     sync.Mutex
	transcriptTs func(name string) string
	onRegister   func(name string)
	m            map[string]*live.Session
	watchers     map[string]*live.Session
	claimed      map[string]bool
	starting     map[string]bool
	messages     *clitext.Messages

	checkpoints   checkpoint.Store
	persists      *inflight.Writes
	compaction    *compaction.Policy
	store         *state.State
	quiet         quiet.Gate
	outboxRoot    string
	arrivals      *signinwait.Arrivals
	ledger        *operatorpost.Ledger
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
			return t.compaction.PercentFor(sess.CompactPercent)
		}
	}
	return t.compaction.PercentFor(nil)
}

func newSessionTable(messages *clitext.Messages, lang languageSource, store reviewStore) *sessionTable {
	table := &sessionTable{m: make(map[string]*live.Session), messages: messages, persists: newPersistWrites(), journal: eventjournal.New(time.Now()), notices: &sessionNotices{}, arrivals: signinwait.NewArrivals(), compaction: &compaction.Policy{}}
	table.reviews = newReviewLoop(messages, lang, store, table.Seed)
	table.relief = newDayRelief()
	return table
}

func sessionTableAfterRestart(messages *clitext.Messages, lang languageSource, store *state.State) (*sessionTable, error) {
	if _, err := store.FailRunningAgentReviews(); err != nil {
		return nil, err
	}
	sessions := newSessionTable(messages, lang, store)
	store.SetSessionLiveness(sessions.Live)
	return sessions, nil
}

func (t *sessionTable) oneShotPersists() *inflight.Writes {
	return t.persists.Child()
}

func (t *sessionTable) register(name string, driver *live.Session) {
	t.mu.Lock()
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
	driver.Bind(audience.Following{Gateways: boundGateways(gateways, sess.BoundGateways()), Levels: sess.NotifyLevels, Salons: sess.Salons})
	return true
}

func (t *sessionTable) unregister(name string, driver *live.Session) {
	t.mu.Lock()
	if t.m[name] == driver {
		delete(t.m, name)
		delete(t.tokens, name)
	}
	t.mu.Unlock()
}

func (t *sessionTable) retire(name string, driver *live.Session, stop context.CancelFunc, done <-chan struct{}) {
	stop()
	<-done
	t.unregister(driver)
}

func (t *sessionTable) lookup(name string) *live.Session {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.m[name]
}

func (t *sessionTable) runLoopHeld(name string) bool {
	return t.Lookup(name) != nil
}

func (t *sessionTable) observe(name string, driver *live.Session) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.watchers == nil {
		t.watchers = make(map[string]*live.Session)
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

func (t *sessionTable) forget(name string, driver *live.Session) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.watchers[name] == driver {
		delete(t.watchers, name)
	}
}

func (t *sessionTable) approvalDriver(name string) *live.Session {
	t.mu.Lock()
	defer t.mu.Unlock()
	if driver := t.m[name]; driver != nil {
		return driver
	}
	return t.watchers[name]
}

func (t *sessionTable) claimIdle(session string) (func(), bool) {
	driver := t.Lookup(session)
	if driver == nil {
		return func() {}, true
	}
	if driver.Backlog.Len() > 0 {
		return nil, false
	}
	return driver.Engine.Claim()
}

func (t *sessionTable) pick(session, value string) bool {
	driver := t.Lookup(session)
	if driver == nil {
		return false
	}
	return driver.Engine.Pick(value) == nil
}

func (t *sessionTable) claimTurnSlot(session string) (func(), bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.claimed[session] || t.starting[session] {
		return nil, false
	}
	release := func() {}
	if driver := t.m[session]; driver != nil {
		held, idle := driver.Engine.Claim()
		if !idle {
			return nil, false
		}
		release = held
	}
	t.claimed = setFlag(t.claimed, session, true)
	return func() {
		release()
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
	driver := t.Lookup(session)
	if driver == nil {
		return false
	}
	driver.Engine.Interrupt()
	return true
}

func (t *sessionTable) Seed(session, task string) bool {
	return t.SeedFrom(session, task, backlog.Handoff{})
}

func (t *sessionTable) SeedFrom(session, task string, handoff backlog.Handoff) bool {
	driver := t.Lookup(session)
	if driver == nil {
		return false
	}
	return driver.Engine.Seed(task, handoff) == nil
}

func (t *sessionTable) SeedAttempt(session, task string, handoff backlog.Handoff) bool {
	driver := t.Lookup(session)
	if driver == nil {
		return false
	}
	return driver.Engine.Offer(task, handoff) == nil
}

func (t *sessionTable) RefuseSeed(session, task string, handoff backlog.Handoff) {
	if driver := t.Lookup(session); driver != nil {
		driver.Engine.Refuse(task, handoff)
	}
}

func (t *sessionTable) postponeResume(session string) {
	driver := t.Lookup(session)
	if driver == nil {
		return
	}
	driver.Voice.Publish(contracts.Event{T: eventwire.EventStatus, Text: driver.Tongue.Text(clitext.ResumePostponed, map[string]any{clitext.ParamName: session})})
}

func (t *sessionTable) attemptSeeder() func(name, task string) bool {
	return func(name, task string) bool { return t.SeedAttempt(name, task, backlog.Handoff{}) }
}

func (t *sessionTable) refuser() func(name, task string) {
	return func(name, task string) { t.RefuseSeed(name, task, backlog.Handoff{}) }
}

func (t *sessionTable) Notify(ctx context.Context, session string, notice contracts.Notice) bool {
	t.notices.Announce(session, notice)
	driver := t.Lookup(session)
	if driver == nil {
		return false
	}
	driver.Delivery.Tell(ctx, notice)
	return true
}

func (t *sessionTable) reachesOperator(session string) bool {
	driver := t.Lookup(session)
	return driver != nil && driver.postsForOperator()
}

func (t *sessionTable) remindApproval(ctx context.Context, session, approvalID string) {
	if driver := t.Asking(session); driver != nil {
		driver.remindApproval(ctx, approvalID)
	}
}

func (t *sessionTable) tellGateways(ctx context.Context, session string, notice contracts.Notice) {
	if driver := t.Lookup(session); driver != nil {
		driver.Delivery.Tell(ctx, notice)
	}
}

func (t *sessionTable) relayToGateways(ctx context.Context, session string, event contracts.Event) {
	if driver := t.Lookup(session); driver != nil {
		driver.Delivery.Relay(ctx, event)
	}
}

func (t *sessionTable) Submit(ctx context.Context, session string, inbound contracts.Inbound) error {
	return t.SubmitFrom(ctx, session, inbound, exchange.Exchange{})
}

func (t *sessionTable) SubmitFrom(ctx context.Context, session string, inbound contracts.Inbound, sent exchange.Exchange) error {
	driver := t.Lookup(session)
	if driver == nil {
		return &NotFoundError{Kind: liveSessionKind, Name: session}
	}
	return driver.Engine.Submit(ctx, inbound, sent, nil)
}

func (t *sessionTable) admitRead(ctx context.Context, session string) error {
	if t.readAdmission == nil {
		return &accessDeniedError{}
	}
	return t.readAdmission(ctx, session)
}
