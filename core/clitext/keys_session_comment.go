package clitext

// Keys of the session comment and pre-review verbs, rendered at the operator boundary.
const (
	CmdParamSessionCommentPath   = "cli.help.param.session.comment.path"
	CmdParamSessionCommentLine   = "cli.help.param.session.comment.line"
	CmdParamSessionCommentBody   = "cli.help.param.session.comment.body"
	CmdParamSessionCommentID     = "cli.help.param.session.comment.id"
	CmdParamSessionPreReviewAxes = "cli.help.param.session.pre_review.axes"

	SessionCommentAdded      = "cli.session.comment.added"
	SessionCommentReplied    = "cli.session.comment.replied"
	SessionCommentResolved   = "cli.session.comment.resolved"
	SessionCommentPath       = "cli.session.comment.path"
	SessionCommentLine       = "cli.session.comment.line"
	SessionCommentEmpty      = "cli.session.comment.empty"
	SessionCommentBody       = "cli.session.comment.body"
	SessionCommentLimit      = "cli.session.comment.limit"
	SessionCommentMissing    = "cli.session.comment.missing"
	SessionCommentPerson     = "cli.session.comment.person"
	SessionCommentOtherAgent = "cli.session.comment.other_agent"

	SessionPreReviewRecorded = "cli.session.pre_review.recorded"
	SessionPreReviewAxes     = "cli.session.pre_review.axes"
	SessionPreReviewRemote   = "cli.session.pre_review.remote"
	SessionPreReviewNoDir    = "cli.session.pre_review.no_dir"
)

func sessionCommentKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamSessionCommentPath:   nil,
		CmdParamSessionCommentLine:   nil,
		CmdParamSessionCommentBody:   nil,
		CmdParamSessionCommentID:     nil,
		CmdParamSessionPreReviewAxes: nil,

		SessionCommentAdded:      {ParamID, ParamName},
		SessionCommentReplied:    {ParamID},
		SessionCommentResolved:   {ParamID},
		SessionCommentPath:       {ParamPath},
		SessionCommentLine:       nil,
		SessionCommentEmpty:      nil,
		SessionCommentBody:       {ParamMax},
		SessionCommentLimit:      {ParamName, ParamMax},
		SessionCommentMissing:    {ParamID},
		SessionCommentPerson:     nil,
		SessionCommentOtherAgent: {ParamName},

		SessionPreReviewRecorded: {ParamName},
		SessionPreReviewAxes:     {ParamValue},
		SessionPreReviewRemote:   {ParamName},
		SessionPreReviewNoDir:    {ParamName},
	}
}
