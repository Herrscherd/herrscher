package host

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgecall"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/delivery"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/readledger"
	"github.com/Herrscherd/herrscher/core/internal/session/salon"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
	"github.com/Herrscherd/herrscher/core/internal/session/voice"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/timeline"
	"github.com/Herrscherd/herrscher/core/usage"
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
	driverNeeds

	turnStartMu sync.Mutex
	turnStart   time.Time
	parked      *parkedturns.Book
	turn        chan struct{}
	running     atomic.Bool
	interrupts  atomic.Uint64

	delivery   *delivery.Delivery
	audience   *audience.Audience
	tongue     *voice.Tongue
	signature  *voice.Signature
	voice      *voice.Voice
	salons     *salon.Listener
	bridge     *bridgecall.Calls
	compaction *compaction.Runner
	queue      *turnqueue.Queue[queued]
	agreements approvaldesk.Memory
	signIns    *signinwait.Gate

	closingForGood atomic.Bool

	seenMu       sync.Mutex
	seen         map[string]bool
	pendingReply *awaitedReply
	drops        *dropQueue

	calls    timeline.Recorder
	turnSpan turnSpan
	activity activityLine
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
	d.salons.Reconcile()
	d.delivery.Followed()
}
