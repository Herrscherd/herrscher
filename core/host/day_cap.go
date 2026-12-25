package host

import (
	"log/slog"

	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type daySpender func(countSubscriptions bool) (float64, error)

type dayCapGate struct {
	inner budgetGate
	state *state.State
	spend daySpender
	log   *slog.Logger
}

func (g dayCapGate) Check(session string) manager.BudgetCheck {
	verdict := g.inner.Check(session)
	if verdict.Reason != 0 {
		return verdict
	}
	defaults := g.state.ExecutionDefaults()
	if defaults.DayCost <= 0 {
		return verdict
	}
	spent, err := g.spend(defaults.Subscriptions)
	if err != nil {
		g.log.Warn("day cost cap checked on a partial usage ledger", "err", err)
	}
	if spent >= defaults.DayCost {
		verdict.Reason = pause.DayCost
	}
	return verdict
}
