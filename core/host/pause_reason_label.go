package host

import (
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

func pauseReasonLabel(reason pause.Reason) clitext.Key {
	switch reason {
	case pause.Cost:
		return clitext.PauseReasonCost
	case pause.Tokens:
		return clitext.PauseTokens
	case pause.CohortCost:
		return clitext.PauseCohortCost
	case pause.CohortTokens:
		return clitext.PauseCohortTokens
	case pause.WorkdirGone:
		return clitext.PauseWorkdirGone
	case pause.DayCost:
		return clitext.PauseDayCost
	}
	return ""
}
