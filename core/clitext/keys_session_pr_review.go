package clitext

const (
	// CmdParamSessionPRReviewAgent is the help key of the --agent parameter of session pr review.
	CmdParamSessionPRReviewAgent = "cli.help.param.session.pr.review_agent"
	// CmdParamSessionPRVerdict is the help key of the --verdict parameter of session pr verdict.
	CmdParamSessionPRVerdict = "cli.help.param.session.pr.verdict"
	// CmdParamSessionPRSummary is the help key of the --summary parameter of session pr verdict.
	CmdParamSessionPRSummary = "cli.help.param.session.pr.summary"
	// CmdParamSessionPRHead is the help key of the --head parameter of session pr verdict.
	CmdParamSessionPRHead = "cli.help.param.session.pr.head"

	SessionPRReviewStarted        = "cli.session.pr.review_started"
	SessionPRReviewEnded          = "cli.session.pr.review_ended"
	SessionPRReviewRunning        = "cli.session.pr.review_running"
	SessionPRReviewAgentUnknown   = "cli.session.pr.review_agent_unknown"
	SessionPRVerdictNoReview      = "cli.session.pr.verdict_no_review"
	SessionPRVerdictNotReviewer   = "cli.session.pr.verdict_not_reviewer"
	SessionPRVerdictDecided       = "cli.session.pr.verdict_decided"
	SessionPRVerdictFailed        = "cli.session.pr.verdict_failed"
	SessionPRVerdictHeadMismatch  = "cli.session.pr.verdict_head_mismatch"
	SessionPRVerdictUnknown       = "cli.session.pr.verdict_unknown"
	SessionPRVerdictSummaryNeeded = "cli.session.pr.verdict_summary_needed"
	SessionPRVerdictSummaryLong   = "cli.session.pr.verdict_summary_long"
	SessionPRVerdictRecorded      = "cli.session.pr.verdict_recorded"
	SessionPRReviewLine           = "cli.session.pr.review_line"
	SessionPRReviewLineSummary    = "cli.session.pr.review_line_summary"
	SessionPRReviewStale          = "cli.session.pr.review_stale"
	SessionPRReviewBrief          = "cli.session.pr.review_brief"

	SessionPRReviewStateRunning  = "cli.session.pr.review_state.running"
	SessionPRReviewStateApproved = "cli.session.pr.review_state.approved"
	SessionPRReviewStateChanges  = "cli.session.pr.review_state.changes"
	SessionPRReviewStateFailed   = "cli.session.pr.review_state.failed"

	ParamSummary  = "Summary"
	ParamReviewed = "Reviewed"
)

func sessionPRReviewKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamSessionPRReviewAgent:  nil,
		CmdParamSessionPRVerdict:      nil,
		CmdParamSessionPRSummary:      nil,
		CmdParamSessionPRHead:         nil,
		SessionPRReviewStarted:        {ParamName, ParamNumber},
		SessionPRReviewEnded:          {ParamNumber, ParamState},
		SessionPRReviewRunning:        {ParamNumber, ParamHead},
		SessionPRReviewAgentUnknown:   {ParamAgent},
		SessionPRVerdictNoReview:      {ParamName},
		SessionPRVerdictNotReviewer:   {ParamName},
		SessionPRVerdictDecided:       {ParamNumber},
		SessionPRVerdictFailed:        {ParamNumber},
		SessionPRVerdictHeadMismatch:  {ParamHead, ParamReviewed},
		SessionPRVerdictUnknown:       {ParamValue},
		SessionPRVerdictSummaryNeeded: nil,
		SessionPRVerdictSummaryLong:   {ParamLimit},
		SessionPRVerdictRecorded:      {ParamNumber, ParamState},
		SessionPRReviewLine:           {ParamState, ParamHead},
		SessionPRReviewLineSummary:    {ParamState, ParamHead, ParamSummary},
		SessionPRReviewStale:          {ParamHead, ParamLive},
		SessionPRReviewBrief:          {ParamURL, ParamNumber, ParamName, ParamBase, ParamHead},

		SessionPRReviewStateRunning:  nil,
		SessionPRReviewStateApproved: nil,
		SessionPRReviewStateChanges:  nil,
		SessionPRReviewStateFailed:   nil,
	}
}
