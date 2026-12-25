package manager

import (
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

func budgetReason(sessionCost float64, sessionTokens uint64,
	costCap float64, tokenCap uint64,
	cohortCost float64, cohortTokens uint64,
	cohortCostCap float64, cohortTokenCap uint64,
) pause.Reason {
	if costCap > 0 && sessionCost >= costCap {
		return pause.Cost
	}
	if tokenCap > 0 && sessionTokens >= tokenCap {
		return pause.Tokens
	}
	if cohortCostCap > 0 && cohortCost >= cohortCostCap {
		return pause.CohortCost
	}
	if cohortTokenCap > 0 && cohortTokens >= cohortTokenCap {
		return pause.CohortTokens
	}
	return 0
}

func remaining(limit, spent uint64) uint64 {
	if spent >= limit {
		return 0
	}
	return limit - spent
}

// SessionBudgetGate enforces per-session and cohort budget caps. It re-derives
// usage from the transcript fold (single source of truth) and persists the
// paused reason when a cap trips at a turn boundary; it also answers how much
// token headroom a turn has, so the host can cut a runaway one mid-flight.
// Injected into the host turn loop via the host's budgetGate interface.
type SessionBudgetGate struct {
	h *Handler
}

type sessionUsage struct {
	cost         float64
	tokens       uint64
	subscription bool
}

// BudgetCheck is the verdict on a live session: why it is capped, and the headroom left before its cap.
type BudgetCheck struct {
	Reason   pause.Reason
	Headroom uint64
	Capped   bool
}

// BudgetGate returns the gate the host consults to check live sessions against their caps.
func (h *Handler) BudgetGate() *SessionBudgetGate { return &SessionBudgetGate{h: h} }

// Check reports why a session must pause and how many tokens its next turn may
// spend before a token cap trips, from one transcript fold. It persists
// PausedReason on a trip, so the session comes back paused across reloads.
func (g *SessionBudgetGate) Check(session string) BudgetCheck {
	handler := g.h
	sess, ok := handler.st.FindSession(session)
	if !ok || !anyCapSet(sess) {
		return BudgetCheck{}
	}
	countSubscriptions := handler.st.ExecutionDefaults().Subscriptions
	own := countedUsage(handler.usageOf(sess), countSubscriptions)
	stk := own.tokens
	var cohortCost float64
	var cohortTokens uint64
	if sess.CohortCostCap > 0 || sess.CohortTokenCap > 0 {
		cohort := cohortTotals(sess, handler.st.SnapshotSessions(), handler.usageOf, countSubscriptions)
		cohortCost, cohortTokens = cohort.cost, cohort.tokens
	}
	reason := budgetReason(own.cost, stk, sess.CostCap, sess.TokenCap, cohortCost, cohortTokens, sess.CohortCostCap, sess.CohortTokenCap)
	if reason != 0 {
		handler.warnIfFailed(handler.st.SetPausedReason(session, reason), "pause "+session)
	}
	headroom := ^uint64(0)
	capped := false
	if sess.TokenCap > 0 {
		headroom, capped = min(headroom, remaining(sess.TokenCap, stk)), true
	}
	if sess.CohortTokenCap > 0 {
		headroom, capped = min(headroom, remaining(sess.CohortTokenCap, cohortTokens)), true
	}
	if !capped {
		headroom = 0
	}
	return BudgetCheck{Reason: reason, Headroom: headroom, Capped: capped}
}

func countedUsage(own sessionUsage, countSubscriptions bool) sessionUsage {
	counted := usage.CountedSpend([]usage.Charge{{Cost: own.cost, Tokens: own.tokens, Subscription: own.subscription}}, countSubscriptions)
	return sessionUsage{cost: counted.Cost, tokens: counted.Tokens, subscription: own.subscription}
}

func cohortMembers(target state.Session, all []state.Session) []state.Session {
	byName := make(map[string]state.Session, len(all))
	children := make(map[string][]string, len(all))
	for i := range all {
		session := all[i]
		byName[session.Name] = session
		if session.Parent != "" && session.Parent != session.Name {
			children[session.Parent] = append(children[session.Parent], session.Name)
		}
	}
	var members []state.Session
	visited := make(map[string]bool)
	var walk func(name string)
	walk = func(name string) {
		if visited[name] {
			return
		}
		visited[name] = true
		member, ok := byName[name]
		if !ok {
			return
		}
		members = append(members, member)
		for _, ch := range children[name] {
			walk(ch)
		}
	}
	walk(state.TreeRoot(all, target.Name))
	return members
}

func nonNegativeCount(count int) uint64 {
	if count < 0 {
		return 0
	}
	return uint64(count)
}

func anyCapSet(sess state.Session) bool {
	return sess.CostCap > 0 || sess.TokenCap > 0 || sess.CohortCostCap > 0 || sess.CohortTokenCap > 0
}
