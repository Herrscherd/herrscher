package budget

import "github.com/Herrscherd/herrscher/core/internal/session/pause"

// Caps are the most a session and its whole tree may spend. A cap left at zero limits nothing.
type Caps struct {
	Cost         float64
	Tokens       uint64
	CohortCost   float64
	CohortTokens uint64
}

// Spent is what a session, or its whole tree, has spent so far.
type Spent struct {
	Cost   float64
	Tokens uint64
}

func enforced() []pause.Reason {
	return []pause.Reason{pause.Cost, pause.Tokens, pause.CohortCost, pause.CohortTokens}
}

func (c Caps) weighsCohort() bool {
	return c.CohortCost > 0 || c.CohortTokens > 0
}

func (c Caps) limitNothing() bool {
	return c.Cost <= 0 && c.Tokens == 0 && !c.weighsCohort()
}

func (c Caps) reachedFor(reason pause.Reason, own, cohort Spent) bool {
	switch reason {
	case pause.Cost:
		return c.Cost > 0 && own.Cost >= c.Cost
	case pause.Tokens:
		return c.Tokens > 0 && own.Tokens >= c.Tokens
	case pause.CohortCost:
		return c.CohortCost > 0 && cohort.Cost >= c.CohortCost
	case pause.CohortTokens:
		return c.CohortTokens > 0 && cohort.Tokens >= c.CohortTokens
	case pause.WorkdirGone, pause.DayCost:
		return false
	}
	return false
}

func (c Caps) firstReached(own, cohort Spent) pause.Reason {
	for _, reason := range enforced() {
		if c.reachedFor(reason, own, cohort) {
			return reason
		}
	}
	return 0
}

func (c Caps) headroom(own, cohort Spent) (uint64, bool) {
	left := ^uint64(0)
	if c.Tokens > 0 {
		left = min(left, remaining(c.Tokens, own.Tokens))
	}
	if c.CohortTokens > 0 {
		left = min(left, remaining(c.CohortTokens, cohort.Tokens))
	}
	if c.Tokens == 0 && c.CohortTokens == 0 {
		return 0, false
	}
	return left, true
}

func remaining(limit, spent uint64) uint64 {
	if spent >= limit {
		return 0
	}
	return limit - spent
}
