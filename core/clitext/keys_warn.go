package clitext

// Keys of the warnings the daemon writes to the operator.
const (
	WarnApprovalsFile             = "cli.warn.approvals_file"
	WarnApprovalsStateRule        = "cli.warn.approvals_state_rule"
	WarnApprovalsLockedRule       = "cli.warn.approvals_locked_rule"
	WarnApprovalsUnreadable       = "cli.warn.approvals_unreadable"
	WarnCommandHandlerOverrun     = "cli.warn.command_handler_overrun"
	WarnCompactorPortMissing      = "cli.warn.compactor_port_missing"
	WarnConfigIgnored             = "cli.warn.config_ignored"
	WarnContextDeltaFileIgnored   = "cli.warn.context_delta_file_ignored"
	WarnContextLimitEnv           = "cli.warn.context_limit_env"
	WarnContextLimitUnknownVendor = "cli.warn.context_limit_unknown_vendor"
	WarnCoordinationRefused       = "cli.warn.coordination_refused"
	WarnEnvIgnored                = "cli.warn.env_ignored"
	WarnHealthServer              = "cli.warn.health_server"
	WarnHistoryPortMissing        = "cli.warn.history_port_missing"
	WarnHubTeardownOverrun        = "cli.warn.hub_teardown_overrun"
	WarnOwnerLinkFailed           = "cli.warn.owner_link_failed"
	WarnPersistOverrun            = "cli.warn.persist_overrun"
	WarnPluginWritesUnknown       = "cli.warn.plugin_writes_unknown"
	WarnSeedBridgeUnjoined        = "cli.warn.seed_bridge_unjoined"
	WarnSelfToolsHandEdited       = "cli.warn.self_tools_hand_edited"
	WarnSessionAcceptFailed       = "cli.warn.session_accept_failed"
	WarnSessionCheckpoint         = "cli.warn.session_checkpoint"
	WarnSessionCompactionNotice   = "cli.warn.session_compaction_notice"
	WarnSessionProjectPin         = "cli.warn.session_project_pin"
	WarnSessionReadCursor         = "cli.warn.session_read_cursor"
	WarnSessionReadEmpty          = "cli.warn.session_read_empty"
	WarnSessionResumeToken        = "cli.warn.session_resume_token"
	WarnSessionReviewFailed       = "cli.warn.session_review_failed"
	WarnSessionSeedTranscript     = "cli.warn.session_seed_transcript"
	WarnSessionStart              = "cli.warn.session_start"
	WarnSessionStartRecovered     = "cli.warn.session_start_recovered"
	WarnSessionTeardownOverrun    = "cli.warn.session_teardown_overrun"
	WarnSessionTranscript         = "cli.warn.session_transcript"
	WarnSessionTurnMarkClear      = "cli.warn.session_turn_mark_clear"
	WarnSessionTurnMarkSet        = "cli.warn.session_turn_mark_set"
	WarnSessionUsage              = "cli.warn.session_usage"
	WarnSSHMultiplexingDisabled   = "cli.warn.ssh_multiplexing_disabled"
	WarnStablePrefixFileIgnored   = "cli.warn.stable_prefix_file_ignored"
	WarnWarningsDropped           = "cli.warn.warnings_dropped"
	WarnWriteStillRunning         = "cli.warn.write_still_running"
)

func warnKeys() map[Key][]string {
	return map[Key][]string{
		WarnApprovalsFile:             {ParamVaultPath},
		WarnApprovalsStateRule:        {ParamRule},
		WarnApprovalsLockedRule:       {ParamRule},
		WarnApprovalsUnreadable:       {ParamVaultPath},
		WarnCommandHandlerOverrun:     {ParamGrace},
		WarnCompactorPortMissing:      {ParamName},
		WarnConfigIgnored:             {ParamFallback, ParamName, ParamValue},
		WarnContextDeltaFileIgnored:   {ParamName, ParamVaultPath, ParamValue},
		WarnContextLimitEnv:           {ParamName},
		WarnContextLimitUnknownVendor: {ParamName},
		WarnCoordinationRefused:       {ParamName, ParamRefusal},
		WarnEnvIgnored:                {ParamFallback, ParamName, ParamValue},
		WarnHealthServer:              nil,
		WarnHistoryPortMissing:        {ParamName},
		WarnHubTeardownOverrun:        {ParamGrace},
		WarnOwnerLinkFailed:           {ParamName},
		WarnPersistOverrun:            {ParamGrace},
		WarnPluginWritesUnknown:       {ParamName, ParamValue},
		WarnSeedBridgeUnjoined:        {ParamGrace},
		WarnSelfToolsHandEdited:       {ParamName, ParamVaultPath},
		WarnSessionAcceptFailed:       {ParamName},
		WarnSessionCheckpoint:         {ParamName},
		WarnSessionCompactionNotice:   {ParamName},
		WarnSessionProjectPin:         {ParamName},
		WarnSessionReadCursor:         {ParamName},
		WarnSessionReadEmpty:          {ParamChannel, ParamName},
		WarnSessionResumeToken:        {ParamName},
		WarnSessionReviewFailed:       {ParamName},
		WarnSessionSeedTranscript:     {ParamName},
		WarnSessionStart:              {ParamName},
		WarnSessionStartRecovered:     {ParamName},
		WarnSessionTeardownOverrun:    {ParamGrace, ParamName},
		WarnSessionTranscript:         {ParamName},
		WarnSessionTurnMarkClear:      {ParamName},
		WarnSessionTurnMarkSet:        {ParamName},
		WarnSessionUsage:              {ParamName},
		WarnSSHMultiplexingDisabled:   {ParamName},
		WarnStablePrefixFileIgnored:   {ParamName, ParamVaultPath, ParamValue},
		WarnWarningsDropped:           {ParamCount},
		WarnWriteStillRunning:         nil,
	}
}
