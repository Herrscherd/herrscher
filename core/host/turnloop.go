package host

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgecall"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/delivery"
	"github.com/Herrscherd/herrscher/core/internal/session/salon"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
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
	turn        chan struct{}
	running     atomic.Bool

	delivery   *delivery.Delivery
	audience   *audience.Audience
	tongue     *voice.Tongue
	signature  *voice.Signature
	voice      *voice.Voice
	salons     *salon.Listener
	bridge     *bridgecall.Calls
	compaction *compaction.Runner
	backlog    *backlog.Backlog
	agreements approvaldesk.Memory
	signIns    *signinwait.Gate

	seenMu sync.Mutex
	seen   map[string]bool

	calls    timeline.Recorder
	turnSpan turnSpan
}

func (d *sessionDriver) bind(following audience.Following) {
	d.audience.Bind(following)
	d.salons.Reconcile()
	d.delivery.Followed()
}
