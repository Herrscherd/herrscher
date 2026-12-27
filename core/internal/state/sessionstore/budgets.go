package sessionstore

import (
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/usage"
)

// Budgets reads and changes what the sessions of Store may spend.
type Budgets struct {
	Store  *state.State
	Writes Writes
}

// Find returns the caps and the pause of the session named name.
func (b Budgets) Find(name string) (budget.Session, bool) {
	session, found := b.Store.FindSession(name)
	if !found {
		return budget.Session{}, false
	}
	return budgeted(&session), true
}

// Cohort returns name and every session under it.
func (b Budgets) Cohort(name string) []budget.Session {
	members := state.TreeMembers(b.Store.SnapshotSessions(), name)
	cohort := make([]budget.Session, len(members))
	for idx := range members {
		cohort[idx] = budgeted(&members[idx])
	}
	return cohort
}

// Pause records why the session named name takes no more turns.
func (b Budgets) Pause(name string, reason pause.Reason) error {
	return b.Store.SetPausedReason(name, reason)
}

// Save records the caps of session with its pause.
func (b Budgets) Save(session budget.Session) error {
	recorded := b.Writes.Begin()
	defer recorded()
	caps := session.Caps
	return b.Store.SetBudget(session.Name, caps.Cost, caps.Tokens, caps.CohortCost, caps.CohortTokens, session.Paused)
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

// Spending weighs what the sessions of Store spent, from their transcripts under Journals. Day returns what every session spent today, with the subscriptions when they count.
type Spending struct {
	Store    *state.State
	Tallies  *transcripts.Cache
	Journals string
	Day      func(countSubscriptions bool) (float64, error)
}

// SpentBy returns what the session named name spent of what counts against a cap.
func (s Spending) SpentBy(name string) budget.Spent {
	session, found := s.Store.FindSession(name)
	if !found {
		return budget.Spent{}
	}
	spent := s.Tallies.Tally(transcripts.Path(s.Journals, name)).Assistant
	return budget.Spent(usage.CountedSpend([]usage.Charge{{
		Cost:         spent.Cost,
		Tokens:       uint64(max(spent.TokensIn+spent.TokensOut, 0)),
		Subscription: s.Store.ConnectionSubscription(session.Connection),
	}}, s.Store.ExecutionDefaults().Subscriptions))
}

// DayCap returns what every session together may spend in a day, 0 for no cap.
func (s Spending) DayCap() float64 {
	return s.Store.ExecutionDefaults().DayCost
}

// DaySpent returns what every session spent today of what counts against the cap.
func (s Spending) DaySpent() (float64, error) {
	return s.Day(s.Store.ExecutionDefaults().Subscriptions)
}
