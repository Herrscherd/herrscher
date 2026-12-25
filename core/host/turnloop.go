package host

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/metrics"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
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
	held           heldTexts
	name           string
	renewLease     func(session string)
	incarnation    string
	agent          string
	activeTurnID   string
	pickTurnID     string
	stateMu        sync.Mutex
	turnStart      time.Time
	parkStore      parkedTurnStore
	parkedClaims   map[string]bool
	heldParked     map[string]bool
	removedParked  map[string]bool
	parkEpoch      atomic.Uint64
	onDayCapParked func()
	turn           chan struct{}
	running        atomic.Bool
	compacting     atomic.Bool
	interrupts     atomic.Uint64
	historyCalls   atomic.Uint64
	channel        string
	outboxRoot     string
	saidElsewhere  bool
	notices        chan noticeDelivery
	quiet          quiet.Gate
	relays         chan relayedEvent
	noticeLog      *slog.Logger
	bindMu         sync.RWMutex
	gateways       []contracts.GatewaySet
	toBridge       chan<- contracts.Event
	bridgeFrames   <-chan contracts.Event
	inbox          chan contracts.Event
	replies        replyRouter
	demuxMu        sync.Mutex
	demuxDone      chan struct{}
	queue          *inputQueue
	renderers      map[string]*gatewayRenderer
	grantMu        sync.Mutex
	grants         map[approval.Request]bool
	verdicts       map[approval.Request]approval.Risk
	slots          map[string]int
	nextSlot       int

	hangup         chan struct{}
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

	attachHosts map[string]bool
	levels      map[string]string
	salons      map[string]string
	released    map[string]bool
	startPoll   func(pollKey, string) context.CancelFunc
	pollers     map[pollKey]context.CancelFunc
	sessions    *sessionTable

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
	read       *readEntry
	resumed    bool
	parkID     string
	parkEpoch  uint64
}

func (d *sessionDriver) boundGateways() []contracts.GatewaySet {
	d.bindMu.RLock()
	defer d.bindMu.RUnlock()
	return slices.Clone(d.gateways)
}

func (d *sessionDriver) attachmentAllowlist() map[string]bool {
	d.bindMu.RLock()
	defer d.bindMu.RUnlock()
	return d.attachHosts
}

func (d *sessionDriver) bind(gws []contracts.GatewaySet, levels, salons map[string]string) {
	d.bindLocked(gws, levels, salons)
	d.reportStranded()
}

func (d *sessionDriver) bindLocked(gws []contracts.GatewaySet, levels, salons map[string]string) {
	d.bindMu.Lock()
	defer d.bindMu.Unlock()
	d.noteBindChange(d.gateways, gws)
	d.assignSlots(gws)
	d.gateways = gws
	d.levels = levels
	d.salons = salons
	d.attachHosts = attachmentHosts(gws)
	d.reconcilePollersLocked(gws)
}

func newSessionDriver(messages *clitext.Messages, name string, gws []contracts.GatewaySet, toBridge chan<- contracts.Event, fromBridge <-chan contracts.Event, warnings io.Writer) *sessionDriver {
	inbox := make(chan contracts.Event)
	driver := &sessionDriver{
		messages:     messages,
		warnings:     warnings,
		name:         name,
		gateways:     gws,
		toBridge:     toBridge,
		bridgeFrames: fromBridge,
		inbox:        inbox,
		queue:        newInputQueue(turnQueueCapacity),
		turn:         make(chan struct{}, 1),
		renderers:    make(map[string]*gatewayRenderer),
		hangup:       make(chan struct{}, 1),
		seen:         make(map[string]bool),
		stageSpent:   make(map[string]bool),
		held:         heldTexts{done: make(chan struct{}), undeliveredSignal: make(chan struct{}, 1)},
		notices:      make(chan noticeDelivery, noticeQueueCapacity),
		relays:       make(chan relayedEvent, noticeQueueCapacity),
		drops:        newDropQueue(),
		noticeLog:    obs.Stderr(false),
		gate:         noBudgetGate{},
		persists:     newPersistWrites(),

		enqueueTimeout: defaultEnqueueTimeout,
		probeWait:      defaultProbeWait,
		compactionWait: compactionCallTimeout,

		attachHosts: attachmentHosts(gws),
	}
	driver.assignSlots(gws)
	driver.replies.wake = make(chan struct{}, 1)
	driver.queue.changed = driver.announceQueue
	return driver
}
