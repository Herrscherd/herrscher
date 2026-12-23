package host

const (
	msgTurnBudgetRefused          messageKey = "turn.budget_refused"
	msgTurnBudgetRefusedParked    messageKey = "turn.budget_refused_parked"
	msgTurnBudgetRefusedParkedDay messageKey = "turn.budget_refused_parked_day"
	msgTurnParkInterrupted        messageKey = "turn.parked_interrupted"
	msgTurnParkStoreFailed        messageKey = "turn.park_store_failed"
	msgTurnMemberLeft             messageKey = "turn.member_left"
	msgPauseReasonCost            messageKey = "pause.reason.cost"
	msgPauseTokens                messageKey = "pause.reason.tokens"
	msgPauseCohortCost            messageKey = "pause.reason.cohort_cost"
	msgPauseCohortTokens          messageKey = "pause.reason.cohort_tokens"
	msgPauseWorkdirGone           messageKey = "pause.reason.workdir_missing"
	msgPauseDayCost               messageKey = "pause.reason.day_cost"
)

const (
	authorParam  = "Author"
	excerptParam = "Excerpt"
)
