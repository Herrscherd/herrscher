package clitext

// Keys of the notices of a turn the driver refuses, keeps or drops.
const (
	TurnBudgetRefused          = "cli.turn.budget_refused"
	TurnBudgetRefusedParked    = "cli.turn.budget_refused_parked"
	TurnBudgetRefusedParkedDay = "cli.turn.budget_refused_parked_day"
	TurnParkInterrupted        = "cli.turn.parked_interrupted"
	TurnParkStoreFailed        = "cli.turn.park_store_failed"
	TurnMemberLeft             = "cli.turn.member_left"
	PauseReasonCost            = "cli.pause.reason.cost"
	PauseTokens                = "cli.pause.reason.tokens"
	PauseCohortCost            = "cli.pause.reason.cohort_cost"
	PauseCohortTokens          = "cli.pause.reason.cohort_tokens"
	PauseWorkdirGone           = "cli.pause.reason.workdir_missing"
	PauseDayCost               = "cli.pause.reason.day_cost"
)

func turnKeys() map[Key][]string {
	return map[Key][]string{
		TurnBudgetRefused:          {ParamReason},
		TurnBudgetRefusedParked:    {ParamReason},
		TurnBudgetRefusedParkedDay: nil,
		TurnParkInterrupted:        {ParamAuthor, ParamExcerpt},
		TurnParkStoreFailed:        nil,
		TurnMemberLeft:             {ParamName},
		PauseReasonCost:            nil,
		PauseTokens:                nil,
		PauseCohortCost:            nil,
		PauseCohortTokens:          nil,
		PauseWorkdirGone:           nil,
		PauseDayCost:               nil,
	}
}
