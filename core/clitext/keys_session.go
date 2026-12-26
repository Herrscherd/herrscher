package clitext

// Keys of the messages of attached sessions and of the session verbs.
const (
	AttachNotAvailable            = "cli.attach.not_available"
	AttachNoSession               = "cli.attach.no_session"
	SessionListEmpty              = "cli.session.list.empty"
	SessionListHeader             = "cli.session.list.header"
	SessionListPullRequest        = "cli.session.list.pull_request"
	SessionWhoEmpty               = "cli.session.who.empty"
	SessionWhoHeader              = "cli.session.who.header"
	SessionLogEmpty               = "cli.session.log.empty"
	SessionBridgeExited           = "cli.session.bridge.exited"
	SessionHistoryEmpty           = "cli.session.history.empty"
	SessionHistoryTurn            = "cli.session.history.turn"
	SessionHistoryPrompt          = "cli.session.history.prompt"
	SessionHistoryReply           = "cli.session.history.reply"
	SessionHistoryNotice          = "cli.session.history.notice"
	SessionHistoryUsage           = "cli.session.history.usage"
	SessionWatchHuman             = "cli.session.watch.human"
	HostFaultFollowMode           = "cli.host.fault.follow_mode"
	HostFaultFollowLevel          = "cli.host.fault.follow_level"
	HostFaultFollowGateway        = "cli.host.fault.follow_gateway"
	HostFaultFollowUnbound        = "cli.host.fault.follow_unbound"
	HostFaultFollowSalon          = "cli.host.fault.follow_salon"
	HostFaultFollowSalonInUse     = "cli.host.fault.follow_salon_in_use"
	HostFaultFollowUnlinked       = "cli.host.fault.follow_unlinked"
	HostFaultAdoptSalon           = "cli.host.fault.adopt_salon"
	HostFaultAdoptSalonInUse      = "cli.host.fault.adopt_salon_in_use"
	HostFaultAdoptBound           = "cli.host.fault.adopt_bound"
	HostWarnSalonArchive          = "cli.host.warn.salon_archive"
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
	SessionWatchBadHistory        = "cli.session.watch.bad_history"
	SessionWatchConflict          = "cli.session.watch.conflict"
	SessionWatchUnknownTurn       = "cli.session.watch.unknown_turn"
	SessionWatchRunningTurn       = "cli.session.watch.running_turn"
	SessionWatchEmptyValue        = "cli.session.watch.empty_value"
	SessionWatchBadTranscript     = "cli.session.watch.bad_transcript"
	SessionClosed                 = "cli.session.closed"
	SessionCloseBranchKept        = "cli.session.close.branch_kept"
	SessionCloseUnsaved           = "cli.session.close.unsaved"
	SessionWorkdirGone            = "cli.session.workdir_gone"
	SessionArchived               = "cli.session.archived"
	SessionArchiveKept            = "cli.session.archive_kept"
	SessionRenamed                = "cli.session.renamed"
	SessionRenameSameName         = "cli.session.rename.same_name"
	SessionChannelLeftOpen        = "cli.session.channel.left_open"
	SessionTranscriptLeft         = "cli.session.rename.transcript_left"
	SessionParticipantsLeft       = "cli.session.rename.participants_left"
	SessionProjectionSetAside     = "cli.session.projection.set_aside"
	SessionScheduleOwnsSession    = "cli.session.rename.schedule_owns"
	SessionBudgetUpdated          = "cli.session.budget.updated"
	SessionSwitchedNoResume       = "cli.session.switch.no_resume"
	SessionSwitchedKept           = "cli.session.switch.kept"
	SessionEffortSet              = "cli.session.effort.set"
	SessionSwitchUnconfirmed      = "cli.session.switch.unconfirmed"
	SessionSwitchedResumed        = "cli.session.switch.resumed"
	SessionSwitchRestartRestored  = "cli.session.switch.restart_restored"
	SessionSwitchPrepareKept      = "cli.session.switch.prepare_kept"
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
	SessionModeUnsupported        = "cli.session.mode.unsupported"
	SessionPicked                 = "cli.session.picked"
	SessionInterrupted            = "cli.session.interrupted"
	SessionCompactMergedKept      = "cli.session.compact.merged_kept"
	SessionCompactMergedReplaced  = "cli.session.compact.merged_replaced"
	SessionAccountNotice          = "cli.session.account.notice"
	SessionAccountNoticeFresh     = "cli.session.account.notice_fresh"
	SessionAccountVendorDefault   = "cli.session.account.vendor_default"
	SessionAccountNative          = "cli.session.account.native"
	SessionAccountThis            = "cli.session.account.this"
	SessionAccountsOfHost         = "cli.session.account.of_host"
	SessionChoiceRefused          = "cli.session.choice_refused"
	SessionGoLive                 = "cli.session.go_live"
	SessionNotCheckpointable      = "cli.session.not_checkpointable"
	SessionPercent                = "cli.session.percent"
	SessionRead                   = "cli.session.read"
	SessionSince                  = "cli.session.since"
	SessionTurnInFlight           = "cli.session.turn_in_flight"
)

func sessionKeys() map[Key][]string {
	return map[Key][]string{
		AttachNotAvailable:            {ParamVerb},
		AttachNoSession:               nil,
		SessionListEmpty:              nil,
		SessionListHeader:             nil,
		SessionListPullRequest:        {ParamNumber, ParamState},
		SessionWhoEmpty:               nil,
		SessionWhoHeader:              {ParamName},
		SessionLogEmpty:               nil,
		SessionBridgeExited:           {ParamName, ParamDetail},
		SessionHistoryEmpty:           nil,
		SessionHistoryTurn:            {ParamID, ParamTime},
		SessionHistoryPrompt:          {ParamMessage},
		SessionHistoryReply:           {ParamMessage},
		SessionHistoryNotice:          {ParamMessage},
		SessionHistoryUsage:           {ParamDuration, ParamIn, ParamOut, ParamCost},
		SessionWatchHuman:             {ParamName, ParamMessage},
		HostFaultFollowMode:           nil,
		HostFaultFollowLevel:          nil,
		HostFaultFollowGateway:        nil,
		HostFaultFollowUnbound:        nil,
		HostFaultFollowSalon:          nil,
		HostFaultFollowSalonInUse:     nil,
		HostFaultFollowUnlinked:       nil,
		HostFaultAdoptSalon:           nil,
		HostFaultAdoptSalonInUse:      nil,
		HostFaultAdoptBound:           nil,
		HostWarnSalonArchive:          nil,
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
		SessionWatchBadHistory:        {ParamArg},
		SessionWatchConflict:          nil,
		SessionWatchUnknownTurn:       {ParamArg},
		SessionWatchRunningTurn:       {ParamArg},
		SessionWatchEmptyValue:        {ParamArg},
		SessionWatchBadTranscript:     nil,
		SessionClosed:                 {ParamName},
		SessionCloseBranchKept:        {ParamBranch},
		SessionCloseUnsaved:           {ParamName},
		SessionWorkdirGone:            {ParamName},
		SessionArchived:               {ParamName},
		SessionArchiveKept:            {ParamCount},
		SessionRenamed:                {ParamName, ParamTo},
		SessionRenameSameName:         {ParamName},
		SessionChannelLeftOpen:        nil,
		SessionTranscriptLeft:         {ParamName},
		SessionParticipantsLeft:       {ParamName},
		SessionProjectionSetAside:     {ParamName, ParamCount},
		SessionScheduleOwnsSession:    {ParamSchedule, ParamName},
		SessionBudgetUpdated:          {ParamCount},
		SessionSwitchedNoResume:       {ParamName, ParamVendor, ParamNote},
		SessionSwitchedKept:           {ParamName, ParamVendor, ParamNote},
		SessionEffortSet:              {ParamName, ParamEffort},
		SessionSwitchUnconfirmed:      {ParamName, ParamVendor, ParamHandoff, ParamNote},
		SessionSwitchedResumed:        {ParamName, ParamVendor, ParamHandoff, ParamNote},
		SessionSwitchRestartRestored:  {ParamName, ParamVendor},
		SessionSwitchPrepareKept:      {ParamName, ParamVendor},
		SessionSwitchRestartLost:      {ParamName},
		SessionApprovalsUnenforced:    {ParamVendor, ParamWhy, ParamName},
		SessionApprovalsUnenforcedNow: {ParamVendor, ParamWhy, ParamName},
		SessionApprovalsNoChannel:     nil,
		SessionApprovalsShared:        {ParamName},
		SessionApprovalsRemoteNoAgent: {ParamName},
		SessionApprovalsHookFailed:    {ParamName},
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
		SessionModeUnsupported:        {ParamName, ParamMode, ParamVendor, ParamWhy},
		SessionPicked:                 {ParamName},
		SessionInterrupted:            {ParamName},
		SessionCompactMergedKept:      {ParamName},
		SessionCompactMergedReplaced:  {ParamName},
		SessionAccountNotice:          {ParamName, ParamAccount},
		SessionAccountNoticeFresh:     {ParamName, ParamAccount},
		SessionAccountVendorDefault:   nil,
		SessionAccountNative:          nil,
		SessionAccountThis:            nil,
		SessionAccountsOfHost:         {ParamHost, ParamAccount},
		SessionChoiceRefused:          {ParamName},
		SessionGoLive:                 {ParamName},
		SessionNotCheckpointable:      {ParamName},
		SessionPercent:                {ParamRaw},
		SessionRead:                   nil,
		SessionSince:                  {ParamRaw},
		SessionTurnInFlight:           {ParamName},
	}
}
