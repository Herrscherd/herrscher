package host

import (
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func pauseReasonLabel(reason state.PauseReason) clitext.Key {
	switch reason {
	case state.PausedCost:
		return clitext.PauseReasonCost
	case state.PausedTokens:
		return clitext.PauseTokens
	case state.PausedCohortCost:
		return clitext.PauseCohortCost
	case state.PausedCohortTokens:
		return clitext.PauseCohortTokens
	case state.PausedWorkdirGone:
		return clitext.PauseWorkdirGone
	case state.PausedDayCost:
		return clitext.PauseDayCost
	}
	return ""
}
