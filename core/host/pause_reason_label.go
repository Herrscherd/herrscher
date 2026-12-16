package host

import "github.com/Herrscherd/herrscher/core/internal/state"

var pauseReasonLabels = map[state.PauseReason]messageKey{
	state.PausedCost:         msgPauseReasonCost,
	state.PausedTokens:       msgPauseTokens,
	state.PausedCohortCost:   msgPauseCohortCost,
	state.PausedCohortTokens: msgPauseCohortTokens,
	state.PausedWorkdirGone:  msgPauseWorkdirGone,
	state.PausedDayCost:      msgPauseDayCost,
}
