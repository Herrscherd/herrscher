package clitext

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
	SessionCommentBody       = "cli.session.comment.body"
	SessionCommentLimit      = "cli.session.comment.limit"
	SessionCommentReplies    = "cli.session.comment.replies"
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
		SessionCommentBody:       nil,
		SessionCommentLimit:      {ParamName},
		SessionCommentReplies:    {ParamID},
		SessionCommentMissing:    {ParamID},
		SessionCommentPerson:     nil,
		SessionCommentOtherAgent: {ParamName},

		SessionPreReviewRecorded: {ParamName},
		SessionPreReviewAxes:     {ParamValue},
		SessionPreReviewRemote:   {ParamName},
		SessionPreReviewNoDir:    {ParamName},
	}
}
