package clitext

// Help keys of the session pr verbs.
const (
	CmdParamSessionPRTitle    = "cli.help.param.session.pr.title"
	CmdParamSessionPRBody     = "cli.help.param.session.pr.body"
	CmdParamSessionPRBase     = "cli.help.param.session.pr.base"
	CmdParamSessionPRDraft    = "cli.help.param.session.pr.draft"
	CmdParamSessionPRPath     = "cli.help.param.session.pr.path"
	CmdParamSessionPRLine     = "cli.help.param.session.pr.line"
	CmdParamSessionPRSide     = "cli.help.param.session.pr.side"
	CmdParamSessionPRLineBody = "cli.help.param.session.pr.line_body"
	CmdParamSessionPRPage     = "cli.help.param.session.pr.page"
	CmdParamSessionPRLimit    = "cli.help.param.session.pr.limit"

	SessionPROpened             = "cli.session.pr.opened"
	SessionPROpenedUnrecorded   = "cli.session.pr.opened_unrecorded"
	SessionPRRefreshUnrecorded  = "cli.session.pr.refresh_unrecorded"
	SessionPROpening            = "cli.session.pr.opening"
	SessionPRStatus             = "cli.session.pr.status"
	SessionPRShow               = "cli.session.pr.show"
	SessionPRNoneRecorded       = "cli.session.pr.none_recorded"
	SessionPRCheck              = "cli.session.pr.check"
	SessionPRChecksEmpty        = "cli.session.pr.checks_empty"
	SessionPRReviewer           = "cli.session.pr.reviewer"
	SessionPRReviewerStale      = "cli.session.pr.reviewer_stale"
	SessionPRReviewersEmpty     = "cli.session.pr.reviewers_empty"
	SessionPRReviewersUnknown   = "cli.session.pr.reviewers_unknown"
	SessionPRCommit             = "cli.session.pr.commit"
	SessionPRCommitsEmpty       = "cli.session.pr.commits_empty"
	SessionPRCommitsNext        = "cli.session.pr.commits_next"
	SessionPRCommitsUnsupported = "cli.session.pr.commits_unsupported"
	SessionPRThread             = "cli.session.pr.thread"
	SessionPRComment            = "cli.session.pr.comment"
	SessionPRResolved           = "cli.session.pr.resolved"
	SessionPRUnresolved         = "cli.session.pr.unresolved"
	SessionPRCommentsEmpty      = "cli.session.pr.comments_empty"
	SessionPRNone               = "cli.session.pr.none"
	SessionPRFileOutside        = "cli.session.pr.file_outside"
	SessionPRFileMissing        = "cli.session.pr.file_missing"
	SessionPRFileDirectory      = "cli.session.pr.file_directory"
	SessionPRFileNotRegular     = "cli.session.pr.file_not_regular"
	SessionPRFileLinePastEnd    = "cli.session.pr.file_line_past_end"
	SessionPRRecorded           = "cli.session.pr.recorded"
	SessionPRRemote             = "cli.session.pr.remote"
	SessionPRNoDir              = "cli.session.pr.no_dir"
	SessionPRNoOrigin           = "cli.session.pr.no_origin"
	SessionPROriginRead         = "cli.session.pr.origin_read"
	SessionPRUnpushed           = "cli.session.pr.unpushed"
	SessionPRRedirected         = "cli.session.pr.redirected"
	SessionPRNoBase             = "cli.session.pr.no_base"
	SessionPRWrongHost          = "cli.session.pr.wrong_host"
	SessionPRNotConnected       = "cli.session.pr.not_connected"
	SessionPRUnauthorized       = "cli.session.pr.unauthorized"
	SessionPRRateLimited        = "cli.session.pr.rate_limited"
	SessionPRResetUnknown       = "cli.session.pr.reset_unknown"
	SessionPRTimedOut           = "cli.session.pr.timed_out"
	SessionPRTimedOutLater      = "cli.session.pr.timed_out_later"
	SessionPRReplyNotRecorded   = "cli.session.pr.reply_not_recorded"
	SessionPRMarkedReady        = "cli.session.pr.marked_ready"
	SessionPRThreadResolved     = "cli.session.pr.thread_resolved"
	SessionPRLineCommented      = "cli.session.pr.line_commented"
	SessionPRCommentEmpty       = "cli.session.pr.comment_empty"
	SessionPRDiffPathInvalid    = "cli.session.pr.diff_path_invalid"
	SessionPRDiffLineInvalid    = "cli.session.pr.diff_line_invalid"
	SessionPRDiffSideInvalid    = "cli.session.pr.diff_side_invalid"
	SessionPRRefInvalid         = "cli.session.pr.ref_invalid"
	SessionPRForgeMissing       = "cli.session.pr.forge_missing"
	SessionPRPagesExceeded      = "cli.session.pr.pages_exceeded"
	SessionPRFailed             = "cli.session.pr.failed"
	SessionPRGitFailed          = "cli.session.pr.git_failed"
	SessionPRGitExited          = "cli.session.pr.git_exited"
	SessionPRForbidden          = "cli.session.pr.forbidden"
	SessionPRForgeNotFound      = "cli.session.pr.forge_not_found"
	SessionPRRepositoryRefused  = "cli.session.pr.repository_refused"
	SessionPROriginInvalid      = "cli.session.pr.origin_invalid"
	SessionPRRecordMismatch     = "cli.session.pr.record_mismatch"
	SessionPRUnknownValue       = "cli.session.pr.unknown_value"
	SessionPRReviewNudge        = "cli.session.pr.review_nudge"
	SessionPREndedMerged        = "cli.session.pr.ended_merged"
	SessionPREndedClosed        = "cli.session.pr.ended_closed"
	SessionEnded                = "cli.session.end.done"
	SessionEndRemoteDeleted     = "cli.session.end.remote_deleted"
	SessionEndRemoteKept        = "cli.session.end.remote_kept"
	SessionEndLocalDeleted      = "cli.session.end.local_deleted"
	SessionEndLocalKept         = "cli.session.end.local_kept"
	SessionEndLocalUnverified   = "cli.session.end.local_unverified"
	SessionEndLocalCheckedOut   = "cli.session.end.local_checked_out"
	SessionEndNoPR              = "cli.session.end.no_pr"
	SessionEndOpen              = "cli.session.end.open"
	SessionEndDetached          = "cli.session.end.detached"
	SessionEndDirty             = "cli.session.end.dirty"
	SessionEndUnpushed          = "cli.session.end.unpushed"
	SessionEndRemoteFailed      = "cli.session.end.remote_failed"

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
	ParamSHA        = "SHA"
	ParamPage       = "Page"
)

func sessionPRKeys() map[Key][]string {
	return map[Key][]string{
		CommandHelpKey([]string{sessionWord, prWord, "open"}):         nil,
		CommandHelpKey([]string{sessionWord, prWord, "status"}):       nil,
		CommandHelpKey([]string{sessionWord, prWord, "show"}):         nil,
		CommandHelpKey([]string{sessionWord, prWord, "checks"}):       nil,
		CommandHelpKey([]string{sessionWord, prWord, "comments"}):     nil,
		CmdParamSessionPRTitle:                                        nil,
		CmdParamSessionPRBody:                                         nil,
		CmdParamSessionPRBase:                                         nil,
		CmdParamSessionPRDraft:                                        nil,
		CommandHelpKey([]string{sessionWord, prWord, "ready"}):        nil,
		CommandHelpKey([]string{sessionWord, prWord, "resolve"}):      nil,
		CommandHelpKey([]string{sessionWord, prWord, "comment-line"}): nil,
		CmdParamSessionPRPath:                                         nil,
		CmdParamSessionPRLine:                                         nil,
		CmdParamSessionPRSide:                                         nil,
		CmdParamSessionPRLineBody:                                     nil,
		CmdParamSessionPRPage:                                         nil,
		CmdParamSessionPRLimit:                                        nil,

		SessionPROpened:             {ParamName, ParamNumber, ParamURL},
		SessionPROpenedUnrecorded:   {ParamName, ParamNumber, ParamURL},
		SessionPRRefreshUnrecorded:  {ParamName, ParamNumber},
		SessionPROpening:            {ParamName},
		SessionPRStatus:             {ParamNumber, ParamState, ParamTitle, ParamURL, ParamHead, ParamBase, ParamMerge},
		SessionPRShow:               {ParamNumber, ParamState, ParamMerge, ParamURL},
		SessionPRNoneRecorded:       {ParamName},
		SessionPRCheck:              {ParamStatus, ParamName, ParamURL},
		SessionPRChecksEmpty:        {ParamNumber},
		SessionPRThread:             {ParamPath, ParamLine, ParamResolution},
		SessionPRComment:            {ParamAuthor, ParamBody},
		SessionPRResolved:           nil,
		SessionPRUnresolved:         nil,
		SessionPRCommentsEmpty:      {ParamNumber},
		SessionPRReviewer:           {ParamAccount, ParamState},
		SessionPRReviewerStale:      {ParamAccount, ParamState},
		SessionPRReviewersEmpty:     {ParamNumber},
		SessionPRReviewersUnknown:   {ParamNumber},
		SessionPRCommit:             {ParamSHA, ParamDate, ParamAuthor, ParamTitle},
		SessionPRCommitsEmpty:       {ParamNumber},
		SessionPRCommitsNext:        {ParamPage},
		SessionPRCommitsUnsupported: nil,
		SessionPRNone:               {ParamName},
		SessionPRFileOutside:        {ParamPath},
		SessionPRFileMissing:        {ParamPath},
		SessionPRFileDirectory:      {ParamPath},
		SessionPRFileNotRegular:     {ParamPath},
		SessionPRFileLinePastEnd:    {ParamPath, ParamLine},
		SessionPRRecorded:           {ParamName, ParamNumber},
		SessionPRRemote:             {ParamName},
		SessionPRNoDir:              {ParamName},
		SessionPRNoOrigin:           {ParamPath},
		SessionPROriginRead:         {ParamPath},
		SessionPRUnpushed:           {ParamBranch},
		SessionPRRedirected:         nil,
		SessionPRNoBase:             nil,
		SessionPRWrongHost:          {ParamHost},
		SessionPRNotConnected:       {ParamForge},
		SessionPRUnauthorized:       {ParamForge},
		SessionPRRateLimited:        {ParamReset},
		SessionPRResetUnknown:       nil,
		SessionPRTimedOut:           nil,
		SessionPRTimedOutLater:      nil,
		SessionPRReplyNotRecorded:   nil,
		SessionPRMarkedReady:        {ParamNumber},
		SessionPRThreadResolved:     {ParamNumber},
		SessionPRLineCommented:      {ParamNumber, ParamPath, ParamLine},
		SessionPRCommentEmpty:       nil,
		SessionPRDiffPathInvalid:    {ParamValue},
		SessionPRDiffLineInvalid:    {ParamValue},
		SessionPRDiffSideInvalid:    {ParamValue},
		SessionPRRefInvalid:         nil,
		SessionPRForgeMissing:       nil,
		SessionPRPagesExceeded:      {ParamPages},
		SessionPRFailed:             nil,
		SessionPRGitFailed:          nil,
		SessionPRGitExited:          {ParamCode},
		SessionPRForbidden:          nil,
		SessionPRForgeNotFound:      nil,
		SessionPRRepositoryRefused:  nil,
		SessionPROriginInvalid:      nil,
		SessionPRRecordMismatch:     nil,
		SessionPRUnknownValue:       {ParamValue},
		SessionPRReviewNudge:        {ParamNumber, ParamCount, ParamData},
		SessionPREndedMerged:        {ParamName, ParamNumber},
		SessionPREndedClosed:        {ParamName, ParamNumber},
		SessionEnded:                {ParamName},
		SessionEndRemoteDeleted:     {ParamBranch},
		SessionEndRemoteKept:        {ParamBranch},
		SessionEndLocalDeleted:      {ParamBranch},
		SessionEndLocalKept:         {ParamBranch},
		SessionEndLocalUnverified:   {ParamBranch},
		SessionEndLocalCheckedOut:   {ParamBranch, ParamPath},
		SessionEndNoPR:              {ParamName},
		SessionEndOpen:              {ParamName, ParamNumber},
		SessionEndDetached:          {ParamName},
		SessionEndDirty:             {ParamName},
		SessionEndUnpushed:          {ParamBranch},
		SessionEndRemoteFailed:      {ParamBranch},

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

const (
	sessionWord = "session"
	prWord      = "pr"
	issueWord   = "issue"
	listWord    = "list"
	setupWord   = "setup"
	pluginWord  = "plugin"
)
