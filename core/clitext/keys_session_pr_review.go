package clitext

// Help keys of the --agent, --verdict, --summary and --head parameters of session pr review and verdict.
const (
	CmdParamSessionPRReviewAgent = "cli.help.param.session.pr.review_agent"
	CmdParamSessionPRVerdict     = "cli.help.param.session.pr.verdict"
	CmdParamSessionPRSummary     = "cli.help.param.session.pr.summary"
	CmdParamSessionPRHead        = "cli.help.param.session.pr.head"
	CmdParamSessionPRAxes        = "cli.help.param.session.pr.axes"

	SessionPRReviewStarted           = "cli.session.pr.review_started"
	SessionPRReviewEnded             = "cli.session.pr.review_ended"
	SessionPRReviewRunning           = "cli.session.pr.review_running"
	SessionPRReviewAgentUnknown      = "cli.session.pr.review_agent_unknown"
	SessionPRVerdictNoReview         = "cli.session.pr.verdict_no_review"
	SessionPRVerdictNotReviewer      = "cli.session.pr.verdict_not_reviewer"
	SessionPRVerdictDecided          = "cli.session.pr.verdict_decided"
	SessionPRVerdictFailed           = "cli.session.pr.verdict_failed"
	SessionPRVerdictHeadMismatch     = "cli.session.pr.verdict_head_mismatch"
	SessionPRVerdictUnknown          = "cli.session.pr.verdict_unknown"
	SessionPRVerdictSummaryNeeded    = "cli.session.pr.verdict_summary_needed"
	SessionPRVerdictSummaryLong      = "cli.session.pr.verdict_summary_long"
	SessionPRAxisUnknown             = "cli.session.pr.axis_unknown"
	SessionPRAxisInvalid             = "cli.session.pr.axis_invalid"
	SessionPRVerdictRecorded         = "cli.session.pr.verdict_recorded"
	SessionPRReviewLine              = "cli.session.pr.review_line"
	SessionPRReviewLineSummary       = "cli.session.pr.review_line_summary"
	SessionPRReviewStale             = "cli.session.pr.review_stale"
	SessionPRReviewBrief             = "cli.session.pr.review_brief"
	SessionPRPreReviewBrief          = "cli.session.pr.pre_review_brief"
	SessionTurnReviewBrief           = "cli.session.pr.turn_review_brief"
	SessionPRAwaitingReview          = "cli.session.pr.awaiting_review"
	SessionPRVerdictRecordedBeforePR = "cli.session.pr.verdict_recorded_before_pr"
	SessionPRVerdictFailedBeforePR   = "cli.session.pr.verdict_failed_before_pr"
	SessionPRVerdictDecidedBeforePR  = "cli.session.pr.verdict_decided_before_pr"

	SessionPRReviewStateRunning  = "cli.session.pr.review_state.running"
	SessionPRReviewStateApproved = "cli.session.pr.review_state.approved"
	SessionPRReviewStateChanges  = "cli.session.pr.review_state.changes"
	SessionPRReviewStateFailed   = "cli.session.pr.review_state.failed"

	ParamSummary  = "Summary"
	ParamReviewed = "Reviewed"
)

func sessionPRReviewKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamSessionPRReviewAgent:     nil,
		CmdParamSessionPRVerdict:         nil,
		CmdParamSessionPRSummary:         nil,
		CmdParamSessionPRHead:            nil,
		CmdParamSessionPRAxes:            nil,
		SessionPRReviewStarted:           {ParamName, ParamNumber},
		SessionPRReviewEnded:             {ParamNumber, ParamState},
		SessionPRReviewRunning:           {ParamNumber, ParamHead},
		SessionPRReviewAgentUnknown:      {ParamAgent},
		SessionPRVerdictNoReview:         {ParamName},
		SessionPRVerdictNotReviewer:      {ParamName},
		SessionPRVerdictDecided:          {ParamNumber},
		SessionPRVerdictFailed:           {ParamNumber},
		SessionPRVerdictHeadMismatch:     {ParamHead, ParamReviewed},
		SessionPRVerdictUnknown:          {ParamValue},
		SessionPRVerdictSummaryNeeded:    nil,
		SessionPRVerdictSummaryLong:      {ParamLimit},
		SessionPRAxisUnknown:             {ParamValue},
		SessionPRAxisInvalid:             {ParamValue},
		SessionPRVerdictRecorded:         {ParamNumber, ParamState},
		SessionPRReviewLine:              {ParamState, ParamHead},
		SessionPRReviewLineSummary:       {ParamState, ParamHead, ParamSummary},
		SessionPRReviewStale:             {ParamHead, ParamLive},
		SessionPRReviewBrief:             {ParamURL, ParamNumber, ParamName, ParamBase, ParamHead},
		SessionPRPreReviewBrief:          {ParamName, ParamBase, ParamHead},
		SessionTurnReviewBrief:           {ParamName, ParamBase, ParamHead},
		SessionPRAwaitingReview:          {ParamName, ParamSession},
		SessionPRVerdictRecordedBeforePR: {ParamState},
		SessionPRVerdictFailedBeforePR:   nil,
		SessionPRVerdictDecidedBeforePR:  nil,

		SessionPRReviewStateRunning:  nil,
		SessionPRReviewStateApproved: nil,
		SessionPRReviewStateChanges:  nil,
		SessionPRReviewStateFailed:   nil,
	}
}
