package clitext

// Keys of the messages of attached sessions and of the session verbs.
const (
	AttachNotAvailable            = "cli.attach.not_available"
	AttachNoSession               = "cli.attach.no_session"
	SessionListEmpty              = "cli.session.list.empty"
	SessionListHeader             = "cli.session.list.header"
	SessionListPullRequest        = "cli.session.list.pull_request"
	SessionListDormant            = "cli.session.list.dormant"
	SessionDormantRefused         = "cli.session.dormant_refused"
	SessionWhoEmpty               = "cli.session.who.empty"
	SessionWhoHeader              = "cli.session.who.header"
	SessionLogEmpty               = "cli.session.log.empty"
	SessionHistoryEmpty           = "cli.session.history.empty"
	SessionHistoryTurn            = "cli.session.history.turn"
	SessionHistoryPrompt          = "cli.session.history.prompt"
	SessionHistoryReply           = "cli.session.history.reply"
	SessionHistoryNotice          = "cli.session.history.notice"
	SessionHistoryUsage           = "cli.session.history.usage"
	SessionWatchHuman             = "cli.session.watch.human"
	SessionWatchStatus            = "cli.session.watch.status"
	SessionWatchSubagent          = "cli.session.watch.subagent"
	SessionWatchNotice            = "cli.session.watch.notice"
	SessionWatchDone              = "cli.session.watch.done"
	SessionWatchAbandoned         = "cli.session.watch.abandoned"
	SessionWatchClosed            = "cli.session.watch.closed"
	SessionWatchDaemonLost        = "cli.session.watch.daemon_lost"
	SessionWatchGap               = "cli.session.watch.gap"
	SessionWatchIdle              = "cli.session.watch.idle"
	SessionWatchEmpty             = "cli.session.watch.empty"
	SessionWatchRenamed           = "cli.session.watch.renamed"
	SessionWatchBadSince          = "cli.session.watch.bad_since"
	SessionWatchOldDaemon         = "cli.session.watch.old_daemon"
	SessionClosed                 = "cli.session.closed"
	SessionCloseBranchKept        = "cli.session.close.branch_kept"
	SessionArchived               = "cli.session.archived"
	SessionRenamed                = "cli.session.renamed"
	SessionRenameSameName         = "cli.session.rename.same_name"
	SessionGatewaysSet            = "cli.session.gateways.set"
	SessionGatewaysUnchanged      = "cli.session.gateways.unchanged"
	SessionGatewaysNotRunning     = "cli.session.gateways.not_running"
	SessionGatewaysMissing        = "cli.session.gateways.missing"
	SessionGatewaysUnknown        = "cli.session.gateways.unknown"
	SessionGatewaysTerminal       = "cli.session.gateways.terminal"
	SessionGatewaysTerminalOnly   = "cli.session.gateways.terminal_only"
	SessionChannelLeftOpen        = "cli.session.channel.left_open"
	SessionTranscriptLeft         = "cli.session.rename.transcript_left"
	SessionParticipantsLeft       = "cli.session.rename.participants_left"
	SessionScheduleOwnsSession    = "cli.session.rename.schedule_owns"
	SessionBudgetUpdated          = "cli.session.budget.updated"
	SessionSwitchedNoResume       = "cli.session.switch.no_resume"
	SessionSwitchUnconfirmed      = "cli.session.switch.unconfirmed"
	SessionSwitchedResumed        = "cli.session.switch.resumed"
	SessionSwitchRestartRestored  = "cli.session.switch.restart_restored"
	SessionSwitchRestartLost      = "cli.session.switch.restart_lost"
	SessionApprovalsUnenforced    = "cli.session.approvals.unenforced"
	SessionApprovalsUnenforcedNow = "cli.session.approvals.unenforced_now"
	SessionApprovalsNoChannel     = "cli.session.approvals.no_channel"
	SessionApprovalsShared        = "cli.session.approvals.shared"
	SessionApprovalsRemoteNoAgent = "cli.session.approvals.remote_no_agent"
	SessionApprovalsHookFailed    = "cli.session.approvals.hook_failed"
	SessionBannerReady            = "cli.session.banner.ready"
	SessionBannerProjectCwd       = "cli.session.banner.project_cwd"
	SessionBannerProject          = "cli.session.banner.project"
	SessionBannerWorktree         = "cli.session.banner.worktree"
	SessionBannerShared           = "cli.session.banner.shared"
	SessionBannerNotGit           = "cli.session.banner.not_git"
	SessionBannerCommand          = "cli.session.banner.command"
	SessionBannerModel            = "cli.session.banner.model"
	SessionRunning                = "cli.session.running"
	SessionResumed                = "cli.session.resumed"
	SessionModeSet                = "cli.session.mode.set"
	SessionModeUnenforced         = "cli.session.mode.unenforced"
	SessionModeRecreateNotice     = "cli.session.mode.bypass_recreate"
	SessionPicked                 = "cli.session.picked"
	SessionInterrupted            = "cli.session.interrupted"
	SessionCompactMergedKept      = "cli.session.compact.merged_kept"
	SessionCompactMergedReplaced  = "cli.session.compact.merged_replaced"
	SessionAccountNotice          = "cli.session.account.notice"
	SessionAccountNoticeFresh     = "cli.session.account.notice_fresh"
	SessionAccountVendorDefault   = "cli.session.account.vendor_default"
	SessionAccountNative          = "cli.session.account.native"
	SessionAccountThis            = "cli.session.account.this"
)

func sessionKeys() map[Key][]string {
	return map[Key][]string{
		AttachNotAvailable:            {ParamVerb},
		AttachNoSession:               nil,
		SessionListEmpty:              nil,
		SessionListHeader:             nil,
		SessionListPullRequest:        {ParamNumber, ParamState},
		SessionListDormant:            {ParamName},
		SessionDormantRefused:         {ParamName},
		SessionWhoEmpty:               nil,
		SessionWhoHeader:              {ParamName},
		SessionLogEmpty:               nil,
		SessionHistoryEmpty:           nil,
		SessionHistoryTurn:            {ParamID, ParamTime},
		SessionHistoryPrompt:          {ParamMessage},
		SessionHistoryReply:           {ParamMessage},
		SessionHistoryNotice:          {ParamMessage},
		SessionHistoryUsage:           {ParamDuration, ParamIn, ParamOut, ParamCost},
		SessionWatchHuman:             {ParamName, ParamMessage},
		SessionWatchStatus:            {ParamMessage},
		SessionWatchSubagent:          {ParamName, ParamState},
		SessionWatchNotice:            {ParamMessage},
		SessionWatchDone:              {ParamIn, ParamOut, ParamCost},
		SessionWatchAbandoned:         nil,
		SessionWatchClosed:            {ParamName},
		SessionWatchDaemonLost:        {ParamSeq},
		SessionWatchGap:               nil,
		SessionWatchIdle:              {ParamName},
		SessionWatchEmpty:             {ParamName},
		SessionWatchRenamed:           {ParamName, ParamTo},
		SessionWatchBadSince:          {ParamArg},
		SessionWatchOldDaemon:         nil,
		SessionClosed:                 {ParamName},
		SessionCloseBranchKept:        {ParamBranch},
		SessionArchived:               {ParamName},
		SessionRenamed:                {ParamName, ParamTo},
		SessionRenameSameName:         {ParamName},
		SessionGatewaysSet:            {ParamName, ParamKind},
		SessionGatewaysUnchanged:      {ParamName, ParamKind},
		SessionGatewaysNotRunning:     {ParamKind},
		SessionGatewaysMissing:        nil,
		SessionGatewaysUnknown:        {ParamKind, ParamWant},
		SessionGatewaysTerminal:       {ParamKind},
		SessionGatewaysTerminalOnly:   {ParamName},
		SessionChannelLeftOpen:        {ParamErr},
		SessionTranscriptLeft:         {ParamName, ParamErr},
		SessionParticipantsLeft:       {ParamName, ParamErr},
		SessionScheduleOwnsSession:    {ParamSchedule, ParamName},
		SessionBudgetUpdated:          {ParamCount},
		SessionSwitchedNoResume:       {ParamName, ParamVendor, ParamNote},
		SessionSwitchUnconfirmed:      {ParamName, ParamVendor, ParamHandoff, ParamNote},
		SessionSwitchedResumed:        {ParamName, ParamVendor, ParamHandoff, ParamNote},
		SessionSwitchRestartRestored:  {ParamName, ParamVendor, ParamErr},
		SessionSwitchRestartLost:      {ParamName, ParamErr, ParamRollbackErr},
		SessionApprovalsUnenforced:    {ParamVendor, ParamWhy, ParamName},
		SessionApprovalsUnenforcedNow: {ParamVendor, ParamWhy, ParamName},
		SessionApprovalsNoChannel:     nil,
		SessionApprovalsShared:        {ParamName},
		SessionApprovalsRemoteNoAgent: {ParamName},
		SessionApprovalsHookFailed:    {ParamErr, ParamName},
		SessionBannerReady:            {ParamName},
		SessionBannerProjectCwd:       nil,
		SessionBannerProject:          {ParamName, ParamRepo},
		SessionBannerWorktree:         {ParamPath, ParamBranch},
		SessionBannerShared:           nil,
		SessionBannerNotGit:           nil,
		SessionBannerCommand:          {ParamCommand},
		SessionBannerModel:            {ParamModel},
		SessionRunning:                {ParamChannel, ParamBanner, ParamApprovals},
		SessionResumed:                {ParamName},
		SessionModeSet:                {ParamName, ParamMode},
		SessionModeUnenforced:         {ParamVendor, ParamName},
		SessionModeRecreateNotice:     nil,
		SessionPicked:                 {ParamName},
		SessionInterrupted:            {ParamName},
		SessionCompactMergedKept:      {ParamName},
		SessionCompactMergedReplaced:  {ParamName},
		SessionAccountNotice:          {ParamName, ParamAccount},
		SessionAccountNoticeFresh:     {ParamName, ParamAccount},
		SessionAccountVendorDefault:   nil,
		SessionAccountNative:          nil,
		SessionAccountThis:            nil,
	}
}
