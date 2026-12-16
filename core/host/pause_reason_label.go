package host

import "github.com/Herrscherd/herrscher/core/internal/state"

func pauseReasonLabel(reason state.PauseReason) messageKey {
	switch reason {
	case state.PausedCost:
		return msgPauseReasonCost
	case state.PausedTokens:
		return msgPauseTokens
	case state.PausedCohortCost:
		return msgPauseCohortCost
	case state.PausedCohortTokens:
		return msgPauseCohortTokens
	case state.PausedWorkdirGone:
		return msgPauseWorkdirGone
	case state.PausedDayCost:
		return msgPauseDayCost
	}
	return ""
}
