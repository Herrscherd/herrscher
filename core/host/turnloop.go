package host

import (
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgecall"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/delivery"
	"github.com/Herrscherd/herrscher/core/internal/session/salon"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/session/voice"
)

type budgetGate interface {
	Check(session string) manager.BudgetCheck
}

type noBudgetGate struct{}

func (noBudgetGate) Check(string) manager.BudgetCheck { return manager.BudgetCheck{} }

type sessionDriver struct {
	driverNeeds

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
	engine     *turn.Engine
}

func (d *sessionDriver) bind(following audience.Following) {
	d.audience.Bind(following)
	d.salons.Reconcile()
	d.delivery.Followed()
}
