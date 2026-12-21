package clitext

// Help keys of the session pr verdict verbs.
const (
	CmdParamSessionPRVerdictBody = "cli.help.param.session.pr.verdict_body"
	CmdParamSessionPRConfirm     = "cli.help.param.session.pr.confirm"

	SessionPRApproved           = "cli.session.pr.approved"
	SessionPRChangesRequested   = "cli.session.pr.changes_requested"
	SessionPRMerged             = "cli.session.pr.merged"
	SessionPRHeadMoved          = "cli.session.pr.head_moved"
	SessionPRHeadChanged        = "cli.session.pr.head_changed"
	SessionPRHeadUnrecorded     = "cli.session.pr.head_unrecorded"
	SessionPRMergeUnconfirmed   = "cli.session.pr.merge_unconfirmed"
	SessionPRMergeRefused       = "cli.session.pr.merge_refused"
	SessionPRReviewBodyRequired = "cli.session.pr.review_body_required"
	SessionPRWriteRefused       = "cli.session.pr.write_refused"
	SessionPRReviewUnsupported  = "cli.session.pr.review_unsupported"
)

func sessionPRVerdictKeys() map[Key][]string {
	return map[Key][]string{
		CommandHelpKey([]string{sessionWord, prWord, "approve"}):         nil,
		CommandHelpKey([]string{sessionWord, prWord, "request-changes"}): nil,
		CommandHelpKey([]string{sessionWord, prWord, "merge"}):           nil,
		CmdParamSessionPRVerdictBody:                                     nil,
		CmdParamSessionPRConfirm:                                         nil,

		SessionPRApproved:           {ParamNumber},
		SessionPRChangesRequested:   {ParamNumber},
		SessionPRMerged:             {ParamNumber},
		SessionPRHeadMoved:          {ParamNumber, ParamHead},
		SessionPRHeadChanged:        {ParamNumber, ParamHead, ParamLive},
		SessionPRHeadUnrecorded:     {ParamNumber},
		SessionPRMergeUnconfirmed:   {ParamName},
		SessionPRMergeRefused:       {ParamNumber, ParamMerge},
		SessionPRReviewBodyRequired: {ParamNumber},
		SessionPRWriteRefused:       {ParamNumber},
		SessionPRReviewUnsupported:  {ParamForge},
	}
}
