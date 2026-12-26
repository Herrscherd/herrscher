package budget

// Cap names one of the limits of a session.
type Cap string

// The caps a session may carry.
const (
	CostCap        Cap = "cost-cap"
	TokenCap       Cap = "token-cap"
	CohortCostCap  Cap = "cohort-cost-cap"
	CohortTokenCap Cap = "cohort-token-cap"
)

// Change is what to set on the caps of a session. A cap left nil keeps its value, and zero lifts it.
type Change struct {
	Cost         *float64
	Tokens       *uint64
	CohortCost   *float64
	CohortTokens *uint64
}

func (c Change) over(caps Caps) Caps {
	return Caps{
		Cost:         chosen(c.Cost, caps.Cost),
		Tokens:       chosen(c.Tokens, caps.Tokens),
		CohortCost:   chosen(c.CohortCost, caps.CohortCost),
		CohortTokens: chosen(c.CohortTokens, caps.CohortTokens),
	}
}

func (c Change) firstAbove(ceilings Caps) (Cap, float64, bool) {
	for _, limit := range []struct {
		name    Cap
		ceiling float64
		above   bool
	}{
		{CostCap, ceilings.Cost, above(c.Cost, ceilings.Cost)},
		{TokenCap, float64(ceilings.Tokens), above(c.Tokens, ceilings.Tokens)},
		{CohortCostCap, ceilings.CohortCost, above(c.CohortCost, ceilings.CohortCost)},
		{CohortTokenCap, float64(ceilings.CohortTokens), above(c.CohortTokens, ceilings.CohortTokens)},
	} {
		if limit.above {
			return limit.name, limit.ceiling, true
		}
	}
	return "", 0, false
}

func chosen[N float64 | uint64](asked *N, current N) N {
	if asked == nil {
		return current
	}
	return *asked
}

func above[N float64 | uint64](asked *N, ceiling N) bool {
	return asked != nil && ceiling > 0 && (*asked <= 0 || *asked > ceiling)
}
