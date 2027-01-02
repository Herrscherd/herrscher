package host

import (
	"context"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access/sessiontoken"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/eventsocket"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/noticefeed"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/dayrelief"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/memorylink"
	"github.com/Herrscherd/herrscher/core/otelexport"
	"github.com/Herrscherd/herrscher/core/usage"
)

type tableNeeds struct {
	messages *clitext.Messages
	language languageSource
	store    *state.State

	keeper     *mcpregistry.Keeper
	memories   memorylink.Source
	recalls    *memory.Recalls
	compaction *compaction.Policy
	telemetry  otelexport.Exporter

	gateways []Deps
	quiet    quiet.Gate
	ledger   *operatorpost.Ledger
	relay    *relay.Hub

	noticeRoutes func() noticeroute.Policy

	outboxRoot       string
	outboundMaxBytes int64
	fileSenders      map[string]gateway.FileSender
}

type sessionTable struct {
	live.Table
	tableNeeds

	mu         sync.Mutex
	rebindMu   sync.Mutex
	agreements agreementBook
	clock      func() time.Time

	checkpoints checkpoint.Store
	persists    *inflight.Writes
	arrivals    *signinwait.Arrivals
	holds       *signinwait.Holds
	turnWaits   *signinwait.Failures

	tokens sessiontoken.Book

	journal *eventjournal.Journal

	events *eventsocket.Socket

	notices *noticefeed.Feed
	held    heldNotices

	reviews *reviewloop.Loop

	relief *dayrelief.Relief
}

func (t *sessionTable) WaitingFor(name string) (string, bool) {
	return t.holds.WaitingFor(name)
}

func (t *sessionTable) percentOfSession(name string) int {
	if t.store != nil {
		if sess, ok := t.store.FindSession(name); ok {
			return t.compaction.PercentFor(sess.CompactPercent)
		}
	}
	return t.compaction.PercentFor(nil)
}

func sessionOwners(store *state.State) func(session string) string {
	if store == nil {
		return func(string) string { return "" }
	}
	return store.PersonOfSession
}

func (needs tableNeeds) reviewed() reviewStore {
	if needs.store == nil {
		return nil
	}
	return needs.store
}

func newSessionTable(needs tableNeeds) *sessionTable {
	if needs.compaction == nil {
		needs.compaction = &compaction.Policy{}
	}
	if needs.relay == nil {
		needs.relay = relay.New(nil, nil)
	}
	started := eventjournal.New(time.Now())
	events := eventsocket.New(started, time.Now)
	table := &sessionTable{tableNeeds: needs, persists: newPersistWrites(), clock: time.Now, journal: started, events: events, notices: noticefeed.New(events, sessionOwners(needs.store)), arrivals: signinwait.NewArrivals(), holds: signinwait.NewHolds(), turnWaits: &signinwait.Failures{}}
	table.reviews = newReviewLoop(needs.messages, needs.language, needs.reviewed(), table.Seed)
	table.relief = dayrelief.New(table.dayReliefNeeds())
	if needs.store != nil {
		needs.store.OnAgentRenamed(table.renameAgent)
	}
	return table
}

func (t *sessionTable) renameAgent(previous, current string) {
	for _, name := range t.Names() {
		if driver := t.Lookup(name); driver != nil {
			driver.RenameAgent(previous, current)
		}
	}
}

func (t *sessionTable) dayReliefNeeds() dayrelief.Needs {
	return dayrelief.Needs{
		Now:    time.Now,
		After:  time.After,
		Window: usage.Range24h.Span(),
		Parked: func() bool { return t.ResumableAfter(pause.DayCost) },
		Resume: t.resumeParkedTurns,
	}
}

func sessionTableAfterRestart(needs tableNeeds) (*sessionTable, error) {
	if _, err := needs.store.FailRunningAgentReviews(); err != nil {
		return nil, err
	}
	sessions := newSessionTable(needs)
	needs.store.SetSessionLiveness(sessions.Live)
	return sessions, nil
}

func (t *sessionTable) oneShotPersists() *inflight.Writes {
	return t.persists.Child()
}

func (t *sessionTable) register(driver *live.Session) {
	t.agreements.open(driver)
	t.mu.Lock()
	t.Register(driver)
	t.mu.Unlock()
	t.tellHeld(driver.Name)
}

func (t *sessionTable) Rebind(store sessionFinder, name string) bool {
	t.rebindMu.Lock()
	defer t.rebindMu.Unlock()
	driver := t.Lookup(name)
	if driver == nil {
		return false
	}
	t.mu.Lock()
	gateways := t.gateways
	t.mu.Unlock()
	sess, ok := store.FindSession(name)
	if !ok {
		return false
	}
	driver.Bind(audience.Following{Gateways: boundGateways(gateways, sess.BoundGateways()), Levels: sess.NotifyLevels, Salons: sess.Salons, Enabled: t.store.GatewayEnabled})
	return true
}

func (t *sessionTable) unregister(driver *live.Session) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.tokens.Forget(driver.Name, func() bool { return t.Unregister(driver) })
	t.agreements.drop(driver)
}

func (t *sessionTable) retire(driver *live.Session, stop context.CancelFunc, done <-chan struct{}) {
	stop()
	<-done
	t.unregister(driver)
}

func (t *sessionTable) watched(driver *live.Session) func() {
	if t == nil {
		return func() {}
	}
	t.Observe(driver)
	return func() { t.Forget(driver) }
}

func (t *sessionTable) telemetryExporter() otelexport.Exporter {
	if t == nil {
		return otelexport.Exporter{}
	}
	return t.telemetry
}

func (t *sessionTable) renewLease(session string) {
	if t == nil {
		return
	}
	t.relay.RenewSession(session)
}

func (t *sessionTable) recallLedger() *memory.Recalls {
	if t == nil {
		return nil
	}
	return t.recalls
}

func (t *sessionTable) attemptSeeder() func(name, task string) bool {
	return func(name, task string) bool { return t.SeedAttempt(name, task, backlog.Handoff{}) }
}

func (t *sessionTable) refuser() func(name, task string) {
	return func(name, task string) { t.RefuseSeed(name, task, backlog.Handoff{}) }
}

func (t *sessionTable) Notify(ctx context.Context, session string, notice contracts.Notice) bool {
	t.notices.Announce(session, notice)
	return t.Tell(ctx, session, notice)
}

func (t *sessionTable) reachesOperator(session string) bool {
	driver := t.Lookup(session)
	return driver != nil && postsForOperator(driver)
}

func (t *sessionTable) remindApproval(ctx context.Context, session, approvalID string) {
	if driver := t.Asking(session); driver != nil {
		remindApproval(ctx, driver, approvalID)
	}
}
