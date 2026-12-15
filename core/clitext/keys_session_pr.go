package clitext

// Help keys of the session pr verbs.
const (
	CmdHelpSessionPROpen      = "cli.help.cmd.session.pr.open"
	CmdHelpSessionPRStatus    = "cli.help.cmd.session.pr.status"
	CmdHelpSessionPRShow      = "cli.help.cmd.session.pr.show"
	CmdHelpSessionPRChecks    = "cli.help.cmd.session.pr.checks"
	CmdHelpSessionPRComments  = "cli.help.cmd.session.pr.comments"
	CmdParamSessionPRName     = "cli.help.param.session.pr.name"
	CmdParamSessionPRTitle    = "cli.help.param.session.pr.title"
	CmdParamSessionPRBody     = "cli.help.param.session.pr.body"
	CmdParamSessionPRBase     = "cli.help.param.session.pr.base"
	CmdParamSessionPRDraft    = "cli.help.param.session.pr.draft"
	CmdHelpSessionPRReady     = "cli.help.cmd.session.pr.ready"
	CmdHelpSessionPRResolve   = "cli.help.cmd.session.pr.resolve"
	CmdHelpSessionPRLine      = "cli.help.cmd.session.pr.comment_line"
	CmdParamSessionPRPath     = "cli.help.param.session.pr.path"
	CmdParamSessionPRLine     = "cli.help.param.session.pr.line"
	CmdParamSessionPRSide     = "cli.help.param.session.pr.side"
	CmdParamSessionPRLineBody = "cli.help.param.session.pr.line_body"
	CmdHelpSessionEnd         = "cli.help.cmd.session.end"
	CmdParamSessionEndName    = "cli.help.param.session.end.name"

	SessionPROpened            = "cli.session.pr.opened"
	SessionPROpenedUnrecorded  = "cli.session.pr.opened_unrecorded"
	SessionPRRefreshUnrecorded = "cli.session.pr.refresh_unrecorded"
	SessionPROpening           = "cli.session.pr.opening"
	SessionPRStatus            = "cli.session.pr.status"
	SessionPRShow              = "cli.session.pr.show"
	SessionPRNoneRecorded      = "cli.session.pr.none_recorded"
	SessionPRCheck             = "cli.session.pr.check"
	SessionPRChecksEmpty       = "cli.session.pr.checks_empty"
	SessionPRThread            = "cli.session.pr.thread"
	SessionPRComment           = "cli.session.pr.comment"
	SessionPRResolved          = "cli.session.pr.resolved"
	SessionPRUnresolved        = "cli.session.pr.unresolved"
	SessionPRCommentsEmpty     = "cli.session.pr.comments_empty"
	SessionPRNone              = "cli.session.pr.none"
	SessionPRRecorded          = "cli.session.pr.recorded"
	SessionPRRemote            = "cli.session.pr.remote"
	SessionPRNoDir             = "cli.session.pr.no_dir"
	SessionPRNoOrigin          = "cli.session.pr.no_origin"
	SessionPROriginRead        = "cli.session.pr.origin_read"
	SessionPRUnpushed          = "cli.session.pr.unpushed"
	SessionPRRedirected        = "cli.session.pr.redirected"
	SessionPRNoBase            = "cli.session.pr.no_base"
	SessionPRWrongHost         = "cli.session.pr.wrong_host"
	SessionPRNotConnected      = "cli.session.pr.not_connected"
	SessionPRUnauthorized      = "cli.session.pr.unauthorized"
	SessionPRRateLimited       = "cli.session.pr.rate_limited"
	SessionPRTimedOut          = "cli.session.pr.timed_out"
	SessionPRReplyNotRecorded  = "cli.session.pr.reply_not_recorded"
	SessionPRMarkedReady       = "cli.session.pr.marked_ready"
	SessionPRThreadResolved    = "cli.session.pr.thread_resolved"
	SessionPRLineCommented     = "cli.session.pr.line_commented"
	SessionPRCommentEmpty      = "cli.session.pr.comment_empty"
	SessionPRDiffPathInvalid   = "cli.session.pr.diff_path_invalid"
	SessionPRDiffLineInvalid   = "cli.session.pr.diff_line_invalid"
	SessionPRDiffSideInvalid   = "cli.session.pr.diff_side_invalid"
	SessionPRRefInvalid        = "cli.session.pr.ref_invalid"
	SessionPRForgeMissing      = "cli.session.pr.forge_missing"
	SessionPRPagesExceeded     = "cli.session.pr.pages_exceeded"
	SessionPRFailed            = "cli.session.pr.failed"
	SessionPRGitFailed         = "cli.session.pr.git_failed"
	SessionPRGitExited         = "cli.session.pr.git_exited"
	SessionPRForbidden         = "cli.session.pr.forbidden"
	SessionPRForgeNotFound     = "cli.session.pr.forge_not_found"
	SessionPRRepositoryRefused = "cli.session.pr.repository_refused"
	SessionPROriginInvalid     = "cli.session.pr.origin_invalid"
	SessionPRRecordMismatch    = "cli.session.pr.record_mismatch"
	SessionPRUnknownValue      = "cli.session.pr.unknown_value"
	SessionPRReviewNudge       = "cli.session.pr.review_nudge"
	SessionPREndedMerged       = "cli.session.pr.ended_merged"
	SessionPREndedClosed       = "cli.session.pr.ended_closed"
	SessionEnded               = "cli.session.end.done"
	SessionEndRemoteDeleted    = "cli.session.end.remote_deleted"
	SessionEndRemoteKept       = "cli.session.end.remote_kept"
	SessionEndLocalDeleted     = "cli.session.end.local_deleted"
	SessionEndLocalKept        = "cli.session.end.local_kept"
	SessionEndLocalUnverified  = "cli.session.end.local_unverified"
	SessionEndLocalCheckedOut  = "cli.session.end.local_checked_out"
	SessionEndNoPR             = "cli.session.end.no_pr"
	SessionEndOpen             = "cli.session.end.open"
	SessionEndDetached         = "cli.session.end.detached"
	SessionEndDirty            = "cli.session.end.dirty"
	SessionEndUnpushed         = "cli.session.end.unpushed"
	SessionEndRemoteFailed     = "cli.session.end.remote_failed"

	SessionPRStateDraft        = "cli.session.pr.state.draft"
	SessionPRStateUnknown      = "cli.session.pr.state.unknown"
	SessionPRStateOpen         = "cli.session.pr.state.open"
	SessionPRStateClosed       = "cli.session.pr.state.closed"
	SessionPRStateMerged       = "cli.session.pr.state.merged"
	SessionPRMergeUnknown      = "cli.session.pr.merge.unknown"
	SessionPRMergeClean        = "cli.session.pr.merge.clean"
	SessionPRMergeConflicting  = "cli.session.pr.merge.conflicting"
	SessionPRMergeBlocked      = "cli.session.pr.merge.blocked"
	SessionPRMergeBehind       = "cli.session.pr.merge.behind"
	SessionPRMergeDraft        = "cli.session.pr.merge.draft"
	SessionPRCheckQueued       = "cli.session.pr.check_status.queued"
	SessionPRCheckInProgress   = "cli.session.pr.check_status.in_progress"
	SessionPRCheckCompleted    = "cli.session.pr.check_status.completed"
	SessionPRConclusionNone    = "cli.session.pr.conclusion.none"
	SessionPRConclusionSuccess = "cli.session.pr.conclusion.success"
	SessionPRConclusionFailure = "cli.session.pr.conclusion.failure"
	SessionPRConclusionNeutral = "cli.session.pr.conclusion.neutral"
	SessionPRConclusionCancel  = "cli.session.pr.conclusion.cancelled"
	SessionPRConclusionSkipped = "cli.session.pr.conclusion.skipped"
	SessionPRConclusionTimeout = "cli.session.pr.conclusion.timed_out"
	SessionPRConclusionAction  = "cli.session.pr.conclusion.action_required"
	SessionPRConclusionOther   = "cli.session.pr.conclusion.other"

	ParamNumber     = "Number"
	ParamTitle      = "Title"
	ParamHead       = "Head"
	ParamLive       = "Live"
	ParamBase       = "Base"
	ParamMerge      = "Merge"
	ParamAuthor     = "Author"
	ParamBody       = "Body"
	ParamResolution = "Resolution"
	ParamReset      = "Reset"
	ParamPages      = "Pages"
	ParamValue      = "Value"
	ParamData       = "Data"
)

func sessionPRKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpSessionPROpen:      nil,
		CmdHelpSessionPRStatus:    nil,
		CmdHelpSessionPRShow:      nil,
		CmdHelpSessionPRChecks:    nil,
		CmdHelpSessionPRComments:  nil,
		CmdParamSessionPRName:     nil,
		CmdParamSessionPRTitle:    nil,
		CmdParamSessionPRBody:     nil,
		CmdParamSessionPRBase:     nil,
		CmdParamSessionPRDraft:    nil,
		CmdHelpSessionPRReady:     nil,
		CmdHelpSessionPRResolve:   nil,
		CmdHelpSessionPRLine:      nil,
		CmdParamSessionPRPath:     nil,
		CmdParamSessionPRLine:     nil,
		CmdParamSessionPRSide:     nil,
		CmdParamSessionPRLineBody: nil,
		CmdHelpSessionEnd:         nil,
		CmdParamSessionEndName:    nil,

		SessionPROpened:            {ParamName, ParamNumber, ParamURL},
		SessionPROpenedUnrecorded:  {ParamName, ParamNumber, ParamURL, ParamErr},
		SessionPRRefreshUnrecorded: {ParamName, ParamNumber},
		SessionPROpening:           {ParamName},
		SessionPRStatus:            {ParamNumber, ParamState, ParamTitle, ParamURL, ParamHead, ParamBase, ParamMerge},
		SessionPRShow:              {ParamNumber, ParamState, ParamMerge, ParamURL},
		SessionPRNoneRecorded:      {ParamName},
		SessionPRCheck:             {ParamStatus, ParamName, ParamURL},
		SessionPRChecksEmpty:       {ParamNumber},
		SessionPRThread:            {ParamPath, ParamLine, ParamResolution},
		SessionPRComment:           {ParamAuthor, ParamBody},
		SessionPRResolved:          nil,
		SessionPRUnresolved:        nil,
		SessionPRCommentsEmpty:     {ParamNumber},
		SessionPRNone:              {ParamName},
		SessionPRRecorded:          {ParamName, ParamNumber},
		SessionPRRemote:            {ParamName},
		SessionPRNoDir:             {ParamName},
		SessionPRNoOrigin:          {ParamPath},
		SessionPROriginRead:        {ParamPath, ParamErr},
		SessionPRUnpushed:          {ParamBranch},
		SessionPRRedirected:        nil,
		SessionPRNoBase:            nil,
		SessionPRWrongHost:         {ParamHost},
		SessionPRNotConnected:      {ParamForge},
		SessionPRUnauthorized:      {ParamForge},
		SessionPRRateLimited:       {ParamReset},
		SessionPRTimedOut:          nil,
		SessionPRReplyNotRecorded:  nil,
		SessionPRMarkedReady:       {ParamNumber},
		SessionPRThreadResolved:    {ParamNumber},
		SessionPRLineCommented:     {ParamNumber, ParamPath, ParamLine},
		SessionPRCommentEmpty:      nil,
		SessionPRDiffPathInvalid:   {ParamValue},
		SessionPRDiffLineInvalid:   {ParamValue},
		SessionPRDiffSideInvalid:   {ParamValue},
		SessionPRRefInvalid:        nil,
		SessionPRForgeMissing:      nil,
		SessionPRPagesExceeded:     {ParamPages},
		SessionPRFailed:            {ParamErr},
		SessionPRGitFailed:         {ParamOutput},
		SessionPRGitExited:         {ParamCode},
		SessionPRForbidden:         nil,
		SessionPRForgeNotFound:     nil,
		SessionPRRepositoryRefused: nil,
		SessionPROriginInvalid:     nil,
		SessionPRRecordMismatch:    nil,
		SessionPRUnknownValue:      {ParamValue},
		SessionPRReviewNudge:       {ParamNumber, ParamCount, ParamData},
		SessionPREndedMerged:       {ParamName, ParamNumber},
		SessionPREndedClosed:       {ParamName, ParamNumber},
		SessionEnded:               {ParamName},
		SessionEndRemoteDeleted:    {ParamBranch},
		SessionEndRemoteKept:       {ParamBranch},
		SessionEndLocalDeleted:     {ParamBranch},
		SessionEndLocalKept:        {ParamBranch},
		SessionEndLocalUnverified:  {ParamBranch},
		SessionEndLocalCheckedOut:  {ParamBranch, ParamPath},
		SessionEndNoPR:             {ParamName},
		SessionEndOpen:             {ParamName, ParamNumber},
		SessionEndDetached:         {ParamName},
		SessionEndDirty:            {ParamName},
		SessionEndUnpushed:         {ParamBranch},
		SessionEndRemoteFailed:     {ParamBranch, ParamErr},

		SessionPRStateDraft:        nil,
		SessionPRStateUnknown:      nil,
		SessionPRStateOpen:         nil,
		SessionPRStateClosed:       nil,
		SessionPRStateMerged:       nil,
		SessionPRMergeUnknown:      nil,
		SessionPRMergeClean:        nil,
		SessionPRMergeConflicting:  nil,
		SessionPRMergeBlocked:      nil,
		SessionPRMergeBehind:       nil,
		SessionPRMergeDraft:        nil,
		SessionPRCheckQueued:       nil,
		SessionPRCheckInProgress:   nil,
		SessionPRCheckCompleted:    nil,
		SessionPRConclusionNone:    nil,
		SessionPRConclusionSuccess: nil,
		SessionPRConclusionFailure: nil,
		SessionPRConclusionNeutral: nil,
		SessionPRConclusionCancel:  nil,
		SessionPRConclusionSkipped: nil,
		SessionPRConclusionTimeout: nil,
		SessionPRConclusionAction:  nil,
		SessionPRConclusionOther:   nil,
	}
}
