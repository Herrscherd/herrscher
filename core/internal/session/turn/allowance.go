package turn

import (
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/timeline"
)

// Allowance is what a session may still spend: the reason that holds it, if any, and the tokens left to a turn when they are counted.
type Allowance struct {
	Reason   pause.Reason
	Headroom uint64
	Capped   bool
}

type ceiling struct {
	headroom uint64
	capped   bool
	reached  bool
}

func (a Allowance) ceiling() ceiling {
	return ceiling{headroom: a.Headroom, capped: a.Capped}
}

func (c *ceiling) crossedBy(event contracts.Event) (uint64, bool) {
	if !c.capped || c.reached {
		return 0, false
	}
	spent := tokensOf(event)
	if spent == 0 || spent < c.headroom {
		return spent, false
	}
	c.reached = true
	return spent, true
}

func (c *ceiling) notice(spent uint64) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeTurnTokenCeiling, Args: []contracts.Arg{
		contracts.Text("Spent", strconv.FormatUint(spent, 10)),
		contracts.Text("Margin", strconv.FormatUint(c.headroom, 10)),
	}}
}

func tokensOf(event contracts.Event) uint64 {
	spend, _ := timeline.SpendOf(event.Body)
	return uint64(max(spend.Tokens, 0)) + uint64(max(spend.TokensIn, 0))
}
