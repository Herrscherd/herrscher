package host

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/usage"
)

func newSessionBudget(store *state.State, sessions *sessionTable, ledger transcriptLedger, log *slog.Logger) *budget.Budget {
	return budget.New(budget.Needs{
		Sessions: budgetedSessions{store: store, writes: persistTracker{persists: sessions.persists}},
		Ledger:   ledger,
		Resume:   sessions.ResumeParkedTurn,
		Log:      log,
	})
}

type budgetedSessions struct {
	store  *state.State
	writes persistTracker
}

func (s budgetedSessions) Find(name string) (budget.Session, bool) {
	session, found := s.store.FindSession(name)
	if !found {
		return budget.Session{}, false
	}
	return budgeted(&session), true
}

func (s budgetedSessions) Cohort(name string) []budget.Session {
	members := state.TreeMembers(s.store.SnapshotSessions(), name)
	cohort := make([]budget.Session, len(members))
	for idx := range members {
		cohort[idx] = budgeted(&members[idx])
	}
	return cohort
}

func (s budgetedSessions) Pause(name string, reason pause.Reason) error {
	return s.store.SetPausedReason(name, reason)
}

func (s budgetedSessions) Save(session budget.Session) error {
	recorded := s.writes.Begin()
	defer recorded()
	caps := session.Caps
	return s.store.SetBudget(session.Name, caps.Cost, caps.Tokens, caps.CohortCost, caps.CohortTokens, session.Paused)
}

func budgeted(session *state.Session) budget.Session {
	return budget.Session{
		Name:   session.Name,
		Parent: session.Parent,
		Paused: session.PausedReason,
		Caps: budget.Caps{
			Cost:         session.CostCap,
			Tokens:       session.TokenCap,
			CohortCost:   session.CohortCostCap,
			CohortTokens: session.CohortTokenCap,
		},
	}
}

type transcriptLedger struct {
	store   *state.State
	folds   *transcripts.Cache
	partDir string
	day     func(countSubscriptions bool) (float64, error)
}

func (l transcriptLedger) SpentBy(name string) budget.Spent {
	session, found := l.store.FindSession(name)
	if !found {
		return budget.Spent{}
	}
	spent := l.folds.Tally(transcripts.Path(l.partDir, name)).Assistant
	return budget.Spent(usage.CountedSpend([]usage.Charge{{
		Cost:         spent.Cost,
		Tokens:       uint64(max(spent.TokensIn+spent.TokensOut, 0)),
		Subscription: l.store.ConnectionSubscription(session.Connection),
	}}, l.store.ExecutionDefaults().Subscriptions))
}

func (l transcriptLedger) DayCap() float64 {
	return l.store.ExecutionDefaults().DayCost
}

func (l transcriptLedger) DaySpent() (float64, error) {
	return l.day(l.store.ExecutionDefaults().Subscriptions)
}

func (h *hub) budgetGate() budgetGate {
	if h.budget == nil {
		return noBudgetGate{}
	}
	return h.budget
}

func withinParentBudget(budgets *budget.Budget, caller string, input contracts.Input) error {
	if budgets == nil {
		return nil
	}
	change, err := sessioncmd.BudgetChange(input)
	if err != nil {
		return err
	}
	refused := budgets.WithinParent(input.Get(paramName), change)
	above, found := errors.AsType[*budget.AboveParentError](refused)
	if !found {
		return refused
	}
	return &admission.DeniedError{Reason: fmt.Sprintf(
		"herrscher: session %q may not set %s of %q to %s: its parent %q is capped at %s, and a session never goes above its parent.",
		caller, above.Cap, above.Session, input.Get(string(above.Cap)), above.Parent, strconv.FormatFloat(above.Ceiling, 'f', -1, 64),
	)}
}
