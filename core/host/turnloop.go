package host

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/metrics"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/delivery"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/readledger"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/otelexport"
	"github.com/Herrscherd/herrscher/core/timeline"
	"github.com/Herrscherd/herrscher/core/usage"
)

const (
	pollInterval          = 50 * time.Millisecond
	maxPollBackoff        = 30 * time.Second
	defaultEnqueueTimeout = 2 * time.Second
)

type budgetGate interface {
	Check(session string) manager.BudgetCheck
}

type noBudgetGate struct{}

func (noBudgetGate) Check(string) manager.BudgetCheck { return manager.BudgetCheck{} }

type tokenGuard struct {
	headroom uint64
	capped   bool
	cut      bool
}

func (g *tokenGuard) trips(event contracts.Event) (uint64, bool) {
	if !g.capped || g.cut {
		return 0, false
	}
	spent := turnTokens(event)
	if spent == 0 || spent < g.headroom {
		return spent, false
	}
	g.cut = true
	return spent, true
}

type sessionSink struct {
	Resume          func(token string)
	Project         func(project string)
	Transcript      func(state.TranscriptEntry) error
	Checkpoint      func(turnID, text string)
	Usage           func(context.Context, []usage.Record)
	TurnOpened      func(turnID string)
	TurnFinished    func(turnID, token string)
	TurnInterrupted func(turnID string)
	TurnSettled     func(turnID string)
}

type sessionDriver struct {
	name           string
	renewLease     func(session string)
	incarnation    string
	agent          string
	mark           turnMark
	turnStartMu    sync.Mutex
	turnStart      time.Time
	parked         *parkedturns.Book
	onDayCapParked func()
	turn           chan struct{}
	running        atomic.Bool
	compacting     atomic.Bool
	interrupts     atomic.Uint64
	historyCalls   atomic.Uint64
	outboxRoot     string
	saidElsewhere  bool
	delivery       *delivery.Delivery
	quiet          quiet.Gate
	noticeLog      *slog.Logger
	audience       *audience.Audience
	listeners      listeners
	link           *bridgelink.Link
	queue          *turnqueue.Queue[queued]
	grantMu        sync.Mutex
	grants         map[approval.Request]bool
	verdicts       map[approval.Request]approval.Risk

	closingForGood atomic.Bool
	enqueueTimeout time.Duration
	probeWait      time.Duration
	compactionWait time.Duration

	signIns      *signInWaits
	signInStore  *state.State
	cursorStore  *state.State
	signInKeeper *mcpregistry.Keeper
	notice       signInNotice
	signInWait   time.Duration
	suspendMu    sync.Mutex
	suspended    chan struct{}

	sessions *sessionTable

	participants string
	persists     *inflight.Writes
	seenMu       sync.Mutex
	seen         map[string]bool
	pendingReply *awaitedReply
	drops        *dropQueue

	metrics *metrics.Registry

	sink sessionSink

	emitTap func(contracts.Event)

	gate budgetGate

	keepsAccess func() bool

	outboundMaxBytes int64
	fileSenders      map[string]contracts.FileSender

	terms             func() modelcatalog.Terms
	compaction        compactionPolicy
	percentOf         func() int
	turnReading       int
	calls             timeline.Recorder
	telemetry         otelexport.Exporter
	turnSpan          turnSpan
	hostSpent         bool
	stageSpent        map[string]bool
	compactMu         sync.Mutex
	compactWaiting    *compactRequest
	compactRegistered func()
	language          func() i18n.Language
	operator          languageSource
	warnings          io.Writer
	messages          *clitext.Messages

	recalls *memory.Recalls
}

type queued struct {
	ev         contracts.Event
	origin     contracts.Conversation
	exchange   exchange
	interrupts uint64
	guaranteed bool
	read       *readledger.Entry
	resumed    bool
	parkID     string
	parkRound  uint64
}

func (q queued) Listed() bool {
	return q.ev.T == eventwire.EventInput
}

func (q queued) Guaranteed() bool {
	return q.guaranteed
}

func (q queued) Resumed() bool {
	return q.resumed
}

func (d *sessionDriver) bind(following audience.Following) {
	d.audience.Bind(following)
	d.listeners.Reconcile(d.audience.Sources)
	d.delivery.Followed()
}

func newSessionDriver(messages *clitext.Messages, name string, gws []contracts.GatewaySet, toBridge chan<- contracts.Event, fromBridge <-chan contracts.Event, warnings io.Writer) *sessionDriver {
	driver := &sessionDriver{
		messages:   messages,
		warnings:   warnings,
		name:       name,
		audience:   audience.New("", audience.Following{Gateways: gws}),
		link:       bridgelink.New(toBridge, fromBridge),
		parked:     parkedturns.New(name, nil),
		turn:       make(chan struct{}, 1),
		seen:       make(map[string]bool),
		stageSpent: make(map[string]bool),
		drops:      newDropQueue(),
		noticeLog:  obs.Stderr(false),
		gate:       noBudgetGate{},
		persists:   newPersistWrites(),

		enqueueTimeout: defaultEnqueueTimeout,
		probeWait:      defaultProbeWait,
		compactionWait: compactionCallTimeout,
	}
	driver.queue = turnqueue.New[queued](turnQueueCapacity, time.Now, driver.announceQueue)
	driver.deliverThrough(quiet.Gate{})
	return driver
}

func (d *sessionDriver) deliverThrough(gate quiet.Gate) {
	d.quiet = gate
	d.delivery = delivery.New(delivery.Needs{
		Session:  d.name,
		Audience: d.audience,
		Quiet:    gate,
		Stamp:    d.stamp,
		Language: d.textLanguage(),
		Spoken:   d.tellLanguage,
		After:    time.After,
		Log:      d.noticeLog,
	})
}
