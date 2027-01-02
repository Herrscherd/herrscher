package clitext

import (
	"maps"
)

// Host failure keys name the catalog texts of the sentinels the host returns.
const (
	HostFaultConversationAccount            = "cli.host.fault.conversation_account"
	HostFaultRemoteProfileAbsent            = "cli.host.fault.remote_profile_absent"
	HostFaultHostAccount                    = "cli.host.fault.host_account"
	HostFaultAccountDisconnected            = "cli.host.fault.account_disconnected"
	HostFaultRemoteAccount                  = "cli.host.fault.remote_account"
	HostFaultSessionTurn                    = "cli.host.fault.session_turn"
	HostFaultBackendCLIMissing              = "cli.host.fault.backend_cli_missing"
	HostFaultAccountSavedRestart            = "cli.host.fault.account_saved_restart"
	HostFaultAccountChanged                 = "cli.host.fault.account_changed"
	HostFaultAccountBadValue                = "cli.host.fault.account_bad_value"
	HostFaultSwitchSameRuntime              = "cli.host.fault.switch_same_runtime"
	HostFaultVendorNotInstalled             = "cli.host.fault.vendor_not_installed"
	HostFaultConversationFork               = "cli.host.fault.conversation_fork"
	HostFaultConversationRestore            = "cli.host.fault.conversation_restore"
	HostFaultScopeConflict                  = "cli.host.fault.scope_conflict"
	HostFaultAnnounceDisabled               = "cli.host.fault.announce_disabled"
	HostFaultAnnounceNoDirect               = "cli.host.fault.announce_no_direct"
	HostFaultAnnounceNoAddress              = "cli.host.fault.announce_no_address"
	HostFaultAnnounceStart                  = "cli.host.fault.announce_start"
	HostFaultAnnounceStopped                = "cli.host.fault.announce_stopped"
	HostFaultPluginAnnounceUnusable         = "cli.host.fault.plugin_announce_unusable"
	HostFaultPluginAddrRefused              = "cli.host.fault.plugin_addr_refused"
	HostFaultRivalMemories                  = "cli.host.fault.rival_memories"
	HostFaultRiskUnreadable                 = "cli.host.fault.risk_unreadable"
	HostFaultWhatInvalid                    = "cli.host.fault.what_invalid"
	HostFaultWhatUnknown                    = "cli.host.fault.what_unknown"
	HostFaultRiskAnswerUnknown              = "cli.host.fault.risk_answer_unknown"
	HostFaultDaemonRequired                 = "cli.host.fault.daemon_required"
	HostFaultStateLockBusy                  = "cli.host.fault.state_lock_busy"
	HostFaultRewindNeedsDaemon              = "cli.host.fault.rewind_needs_daemon"
	HostFaultForkNeedsDaemon                = "cli.host.fault.fork_needs_daemon"
	HostFaultKeysVaultName                  = "cli.host.fault.keys_vault_name"
	HostFaultKeyVault                       = "cli.host.fault.key_vault"
	HostFaultVaultUnknownVersion            = "cli.host.fault.vault_unknown_version"
	HostFaultVaultKeyAbsent                 = "cli.host.fault.vault_key_absent"
	HostFaultVaultKeyringTimeout            = "cli.host.fault.vault_keyring_timeout"
	HostFaultVaultKeyFileOpen               = "cli.host.fault.vault_key_file_open"
	HostFaultVaultKeyNotRegular             = "cli.host.fault.vault_key_not_regular"
	HostFaultVaultKeyLength                 = "cli.host.fault.vault_key_length"
	HostFaultVaultKeyEncoding               = "cli.host.fault.vault_key_encoding"
	HostFaultNatsNeedsTLSURL                = "cli.host.fault.nats_needs_tls_url"
	HostFaultNatsURLNamesNoServer           = "cli.host.fault.nats_url_names_no_server"
	HostFaultVaultLocked                    = "cli.host.fault.vault_locked"
	HostFaultVaultEmptySecret               = "cli.host.fault.vault_empty_secret"
	HostFaultVaultNotFound                  = "cli.host.fault.vault_not_found"
	HostFaultVaultBadName                   = "cli.host.fault.vault_bad_name"
	HostFaultVaultNothingToRotate           = "cli.host.fault.vault_nothing_to_rotate"
	HostFaultVaultWriteInProgress           = "cli.host.fault.vault_write_in_progress"
	HostFaultVaultNotPostQuantum            = "cli.host.fault.vault_not_post_quantum"
	HostFaultVaultBadRecipient              = "cli.host.fault.vault_bad_recipient"
	HostFaultVaultExportTooLarge            = "cli.host.fault.vault_export_too_large"
	HostFaultVaultExportWrite               = "cli.host.fault.vault_export_write"
	HostFaultVaultExportExists              = "cli.host.fault.vault_export_exists"
	HostFaultVaultExportOut                 = "cli.host.fault.vault_export_out"
	HostFaultHostFlagDaemon                 = "cli.host.fault.host_flag_daemon"
	HostFaultCheckpointNumber               = "cli.host.fault.checkpoint_number"
	HostFaultNotCheckpointable              = "cli.host.fault.not_checkpointable"
	HostFaultForkNoWorktree                 = "cli.host.fault.fork_no_worktree"
	HostFaultCompactUnsupported             = "cli.host.fault.compact_unsupported"
	HostFaultBridgeGone                     = "cli.host.fault.bridge_gone"
	HostFaultHistoryTimeout                 = "cli.host.fault.history_timeout"
	HostFaultCompactionTimeout              = "cli.host.fault.compaction_timeout"
	HostFaultTurnQueueFull                  = "cli.host.fault.turn_queue_full"
	HostFaultTurnQueueFullAfterSend         = "cli.host.fault.turn_queue_full_after_send"
	HostFaultDemuxStopped                   = "cli.host.fault.demux_stopped"
	HostFaultContextBusy                    = "cli.host.fault.context_busy"
	HostFaultTooManyEdits                   = "cli.host.fault.too_many_edits"
	HostFaultTailnetPort                    = "cli.host.fault.tailnet_port"
	HostFaultHealthNotReady                 = "cli.host.fault.health_not_ready"
	HostFaultNoCompactorFactory             = "cli.host.fault.no_compactor_factory"
	HostFaultNilCompactor                   = "cli.host.fault.nil_compactor"
	HostFaultNoCompactorPlugin              = "cli.host.fault.no_compactor_plugin"
	HostFaultCompactQueueFull               = "cli.host.fault.compact_queue_full"
	HostFaultWarningAbandoned               = "cli.host.fault.warning_abandoned"
	HostFaultWarningLate                    = "cli.host.fault.warning_late"
	HostFaultRequestNameMissing             = "cli.host.fault.request_name_missing"
	HostFaultApproveRuleUsesRules           = "cli.host.fault.approve_rule_uses_rules"
	HostFaultApproveAskUnauthenticated      = "cli.host.fault.approve_ask_unauthenticated"
	HostFaultMcpHeaderNoDaemon              = "cli.host.fault.mcp_header_no_daemon"
	HostFaultSeedWithoutApprovalDesk        = "cli.host.fault.seed_without_approval_desk"
	HostFaultUsageEmptyValue                = "cli.host.fault.usage_empty_value"
	HostFaultMemoryLocateUnsupported        = "cli.host.fault.memory_locate_unsupported"
	HostFaultMemoryForgetUnsupported        = "cli.host.fault.memory_forget_unsupported"
	HostFaultMemoryRecallsUnreadable        = "cli.host.fault.memory_recalls_unreadable"
	HostFaultMemoryRecallsNotCleared        = "cli.host.fault.memory_recalls_not_cleared"
	HostFaultMemoryRecallItemsInvalid       = "cli.host.fault.memory_recall_items_invalid"
	HostFaultMemoryRecallItemsMax           = "cli.host.fault.memory_recall_items_max"
	HostFaultMemoryRecallBudgetInvalid      = "cli.host.fault.memory_recall_budget_invalid"
	HostFaultMemoryRecallBudgetMin          = "cli.host.fault.memory_recall_budget_min"
	HostFaultMemoryRecallSettingsUnreadable = "cli.host.fault.memory_recall_settings_unreadable"
	HostFaultCommandSocketEmpty             = "cli.host.fault.command_socket_empty"
	HostFaultApprovalNotOwned               = "cli.host.fault.approval_not_owned"
	HostFaultApprovalPickMalformed          = "cli.host.fault.approval_pick_malformed"
	HostFaultProtocolMismatch               = "cli.host.fault.protocol_mismatch"
	HostFaultEventProtocolMismatch          = "cli.host.fault.event_protocol_mismatch"
	HostFaultNoGatewayPlugin                = "cli.host.fault.no_gateway_plugin"
	HostFaultGatewayFactoryEmpty            = "cli.host.fault.gateway_factory_empty"
	HostFaultHostNameMissing                = "cli.host.fault.host_name_missing"
	HostFaultLocalHostReserved              = "cli.host.fault.local_host_reserved"
	HostFaultNoMemoryPlugin                 = "cli.host.fault.no_memory_plugin"
	HostFaultPrincipalMissing               = "cli.host.fault.principal_missing"
	HostFaultPrincipalExample               = "cli.host.fault.principal_example"
	HostFaultLocalPrincipalRole             = "cli.host.fault.local_principal_role"
	HostFaultUIProfileTooLarge              = "cli.host.fault.ui_profile_too_large"
	HostFaultUIProfileNotJSON               = "cli.host.fault.ui_profile_not_json"
	HostFaultUIProfileNoPerson              = "cli.host.fault.ui_profile_no_person"
	HostFaultUIProfileRevisionStale         = "cli.host.fault.ui_profile_revision_stale"
	HostFaultUICatalog                      = "cli.host.fault.ui_catalog"
	HostFaultUIAppTooLarge                  = "cli.host.fault.ui_app_too_large"
	HostFaultUIAppNotJSON                   = "cli.host.fault.ui_app_not_json"
	HostFaultUIAppID                        = "cli.host.fault.ui_app_id"
	HostFaultUIAppInvalid                   = "cli.host.fault.ui_app_invalid"
	HostFaultUIAppCollides                  = "cli.host.fault.ui_app_collides"
	HostFaultUIAppLimit                     = "cli.host.fault.ui_app_limit"
	HostFaultUIAppExists                    = "cli.host.fault.ui_app_exists"
	HostFaultUIAppMissing                   = "cli.host.fault.ui_app_missing"
	HostFaultUIAppRevisionStale             = "cli.host.fault.ui_app_revision_stale"
	HostFaultUIAppNoPerson                  = "cli.host.fault.ui_app_no_person"
	HostFaultEnvKey                         = "cli.host.fault.env_key"
	HostFaultEnvValue                       = "cli.host.fault.env_value"
	HostFaultEnvValueTooLong                = "cli.host.fault.env_value_too_long"
	HostFaultEnvNoFile                      = "cli.host.fault.env_no_file"
	HostFaultEnvNoSuchKey                   = "cli.host.fault.env_no_such_key"
	HostFaultEnvNoSuchSecret                = "cli.host.fault.env_no_such_secret"
	HostFaultSecretFromSession              = "cli.host.fault.secret_from_session"
	HostFaultSettingsNoPlugin               = "cli.host.fault.settings_no_plugin"
	HostFaultSettingsUndeclared             = "cli.host.fault.settings_undeclared"
	HostFaultSettingsNoEnv                  = "cli.host.fault.settings_no_env"
	HostFaultSettingsNoValue                = "cli.host.fault.settings_no_value"
	HostFaultSettingSecretName              = "cli.host.fault.setting_secret_name"
	HostFaultSettingRequired                = "cli.host.fault.setting_required"
	HostFaultSettingURL                     = "cli.host.fault.setting_url"
	HostFaultSettingNumber                  = "cli.host.fault.setting_number"
	HostFaultSettingDuration                = "cli.host.fault.setting_duration"
	HostFaultSettingBool                    = "cli.host.fault.setting_bool"
	HostFaultSettingChoice                  = "cli.host.fault.setting_choice"
	HostFaultSessionOriginForged            = "cli.host.fault.session_origin_forged"
	HostFaultSessionOriginUnknown           = "cli.host.fault.session_origin_unknown"
	HostFaultEnvRequestOutside              = "cli.host.fault.env_request_outside"
	HostFaultEnvRequestUnheard              = "cli.host.fault.env_request_unheard"
	HostFaultEnvQuote                       = "cli.host.fault.env_quote"
	HostFaultSelfToolsSilent                = "cli.host.fault.self_tools_silent"
	HostFaultSourceNotSet                   = "cli.host.fault.source_not_set"
	HostFaultWorktreeSubcommand             = "cli.host.fault.worktree_subcommand"
	HostFaultWorktreeMaterializeRequired    = "cli.host.fault.worktree_materialize_required"
	HostFaultSeedTimeout                    = "cli.host.fault.seed_timeout"
	HostFaultSeedArchivedSession            = "cli.host.fault.seed_archived_session"
	HostFaultSeedRefusedBudget              = "cli.host.fault.seed_refused_budget"
	HostFaultSeedAbandoned                  = "cli.host.fault.seed_abandoned"
	HostFaultNoBackendPlugin                = "cli.host.fault.no_backend_plugin"
	HostFaultDefaultBackendUnset            = "cli.host.fault.default_backend_unset"
	HostFaultHostNoneRegistered             = "cli.host.fault.host_none_registered"
	HostFaultGatewayOnlyNoModel             = "cli.host.fault.gateway_only_no_model"
	HostFaultFanoutNoTasks                  = "cli.host.fault.fanout_no_tasks"
	HostFaultRouteEmptyTask                 = "cli.host.fault.route_empty_task"
	HostFaultRouteNoAgent                   = "cli.host.fault.route_no_agent"
	HostFaultSealExpectedPositive           = "cli.host.fault.seal_expected_positive"
	HostFaultDiscoveryNoAnswer              = "cli.host.fault.discovery_no_answer"
	HostFaultCacheLockBusy                  = "cli.host.fault.cache_lock_busy"
	HostFaultLockNotOwned                   = "cli.host.fault.lock_not_owned"
	HostFaultLockSymlink                    = "cli.host.fault.lock_symlink"
	HostFaultLockUnsupportedPlatform        = "cli.host.fault.lock_unsupported_platform"
	HostFaultNoPendingChoice                = "cli.host.fault.no_pending_choice"
	HostFaultHandoffTargets                 = "cli.host.fault.handoff_targets"
	HostFaultHandoffAgentTargets            = "cli.host.fault.handoff_agent_targets"
	HostFaultHandoffAgentHost               = "cli.host.fault.handoff_agent_host"
	HostFaultHandoffNoSource                = "cli.host.fault.handoff_no_source"
	HostFaultHandoffBusy                    = "cli.host.fault.handoff_busy"
	HostFaultHandoffQuota                   = "cli.host.fault.handoff_quota"
	HostFaultShellRefused                   = "cli.host.fault.shell_refused"
	HostFaultProxyUnknownChannel            = "cli.host.fault.proxy_unknown_channel"
	HostFaultTerminalRunMissing             = "cli.host.fault.terminal_run_missing"
	HostFaultTerminalRunOrphan              = "cli.host.fault.terminal_run_orphan"
	HostFaultProxyDaemonAbsent              = "cli.host.fault.proxy_daemon_absent"
	HostFaultProxyDialFailed                = "cli.host.fault.proxy_dial_failed"
	HostFaultProxyUnsupportedPlatform       = "cli.host.fault.proxy_unsupported_platform"
	HostFaultProxyNoHalfClose               = "cli.host.fault.proxy_no_half_close"
	HostFaultDaemonEventsUnreachable        = "cli.host.fault.daemon_events_unreachable"
	HostFaultDaemonInstanceUnrecorded       = "cli.host.fault.daemon_instance_unrecorded"
	HostFaultNoRuntimeDir                   = "cli.host.fault.no_runtime_dir"
	HostFaultHubClosed                      = "cli.host.fault.hub_closed"
	HostFaultBackstageLimit                 = "cli.host.fault.backstage_limit"
	HostFaultDelegatePostureEscalation      = "cli.host.fault.delegate_posture_escalation"
	HostFaultStillStopping                  = "cli.host.fault.still_stopping"
	HostFaultSocketTaken                    = "cli.host.fault.socket_taken"
	HostFaultEmptyShellCommand              = "cli.host.fault.empty_shell_command"
	HostFaultUnknownShellSession            = "cli.host.fault.unknown_shell_session"
	HostFaultRemoteShellSession             = "cli.host.fault.remote_shell_session"
	HostFaultAccessRefusalTextUnavailable   = "cli.host.fault.access_refusal_text_unavailable"
	HostFaultUnknownRoleRefusal             = "cli.host.fault.unknown_role_refusal"
)

// HostErrorParams returns the params each host failure key declares.
func HostErrorParams() map[Key][]string {
	return maps.Clone(hostErrKeys())
}

func hostErrKeys() map[Key][]string {
	return map[Key][]string{
		HostFaultConversationAccount:            nil,
		HostFaultRemoteProfileAbsent:            nil,
		HostFaultHostAccount:                    {ParamVendor, ParamName, ParamHost},
		HostFaultAccountDisconnected:            nil,
		HostFaultRemoteAccount:                  nil,
		HostFaultSessionTurn:                    nil,
		HostFaultBackendCLIMissing:              nil,
		HostFaultAccountSavedRestart:            nil,
		HostFaultAccountChanged:                 nil,
		HostFaultAccountBadValue:                nil,
		HostFaultSwitchSameRuntime:              nil,
		HostFaultVendorNotInstalled:             nil,
		HostFaultConversationFork:               nil,
		HostFaultConversationRestore:            nil,
		HostFaultScopeConflict:                  nil,
		HostFaultAnnounceDisabled:               nil,
		HostFaultAnnounceNoDirect:               nil,
		HostFaultAnnounceNoAddress:              nil,
		HostFaultAnnounceStart:                  nil,
		HostFaultAnnounceStopped:                nil,
		HostFaultPluginAnnounceUnusable:         nil,
		HostFaultPluginAddrRefused:              nil,
		HostFaultRivalMemories:                  nil,
		HostFaultRiskUnreadable:                 {ParamChoices},
		HostFaultRiskAnswerUnknown:              nil,
		HostFaultWhatInvalid:                    {ParamChoices},
		HostFaultWhatUnknown:                    nil,
		HostFaultDaemonRequired:                 nil,
		HostFaultStateLockBusy:                  nil,
		HostFaultRewindNeedsDaemon:              nil,
		HostFaultForkNeedsDaemon:                nil,
		HostFaultKeysVaultName:                  nil,
		HostFaultKeyVault:                       nil,
		HostFaultVaultUnknownVersion:            nil,
		HostFaultVaultKeyAbsent:                 nil,
		HostFaultVaultKeyringTimeout:            nil,
		HostFaultVaultKeyFileOpen:               nil,
		HostFaultVaultKeyNotRegular:             nil,
		HostFaultVaultKeyLength:                 nil,
		HostFaultVaultKeyEncoding:               nil,
		HostFaultNatsNeedsTLSURL:                nil,
		HostFaultNatsURLNamesNoServer:           nil,
		HostFaultVaultLocked:                    nil,
		HostFaultVaultEmptySecret:               nil,
		HostFaultVaultNotFound:                  nil,
		HostFaultVaultBadName:                   nil,
		HostFaultVaultNothingToRotate:           nil,
		HostFaultVaultWriteInProgress:           nil,
		HostFaultVaultNotPostQuantum:            nil,
		HostFaultVaultBadRecipient:              nil,
		HostFaultVaultExportTooLarge:            nil,
		HostFaultVaultExportWrite:               nil,
		HostFaultVaultExportExists:              nil,
		HostFaultVaultExportOut:                 nil,
		HostFaultHostFlagDaemon:                 nil,
		HostFaultCheckpointNumber:               nil,
		HostFaultNotCheckpointable:              nil,
		HostFaultForkNoWorktree:                 nil,
		HostFaultCompactUnsupported:             nil,
		HostFaultBridgeGone:                     nil,
		HostFaultHistoryTimeout:                 nil,
		HostFaultCompactionTimeout:              nil,
		HostFaultTurnQueueFull:                  nil,
		HostFaultTurnQueueFullAfterSend:         nil,
		HostFaultDemuxStopped:                   nil,
		HostFaultContextBusy:                    nil,
		HostFaultTooManyEdits:                   nil,
		HostFaultTailnetPort:                    nil,
		HostFaultHealthNotReady:                 nil,
		HostFaultNoCompactorFactory:             nil,
		HostFaultNilCompactor:                   nil,
		HostFaultNoCompactorPlugin:              nil,
		HostFaultCompactQueueFull:               nil,
		HostFaultWarningAbandoned:               nil,
		HostFaultWarningLate:                    nil,
		HostFaultRequestNameMissing:             nil,
		HostFaultApproveModeUsage:               {ParamModes},
		HostFaultApproveRuleLocked:              {ParamRule},
		HostFaultApproveRuleUnknown:             {ParamRule},
		HostFaultApproveRuleMalformed:           {ParamRule},
		HostFaultApproveRuleDecision:            {ParamDecision, ParamRule},
		HostFaultConnectionAuthConflict:         nil,
		HostFaultApproveModeUnknown:             {ParamMode, ParamModes},
		HostFaultApproveRuleUsesRules:           nil,
		HostFaultApproveAskUnauthenticated:      nil,
		HostFaultMcpHeaderNoDaemon:              nil,
		HostFaultSeedWithoutApprovalDesk:        nil,
		HostFaultUsageEmptyValue:                nil,
		HostFaultMemoryLocateUnsupported:        nil,
		HostFaultMemoryForgetUnsupported:        nil,
		HostFaultMemoryRecallsUnreadable:        {ParamPath},
		HostFaultMemoryRecallsNotCleared:        nil,
		HostFaultMemoryRecallItemsInvalid:       {ParamValue},
		HostFaultMemoryRecallItemsMax:           {ParamValue, ParamMax},
		HostFaultMemoryRecallBudgetInvalid:      {ParamValue},
		HostFaultMemoryRecallBudgetMin:          {ParamValue, ParamMin},
		HostFaultMemoryRecallSettingsUnreadable: {ParamPath},
		HostFaultCommandSocketEmpty:             nil,
		HostFaultApprovalNotOwned:               nil,
		HostFaultApprovalPickMalformed:          nil,
		HostFaultProtocolMismatch:               nil,
		HostFaultEventProtocolMismatch:          nil,
		HostFaultNoGatewayPlugin:                nil,
		HostFaultGatewayFactoryEmpty:            nil,
		HostFaultHostNameMissing:                nil,
		HostFaultLocalHostReserved:              nil,
		HostFaultNoMemoryPlugin:                 nil,
		HostFaultPrincipalMissing:               nil,
		HostFaultPrincipalExample:               nil,
		HostFaultLocalPrincipalRole:             nil,
		HostFaultUIProfileTooLarge:              nil,
		HostFaultUIProfileNotJSON:               nil,
		HostFaultUIProfileNoPerson:              nil,
		HostFaultUIProfileRevisionStale:         nil,
		HostFaultUICatalog:                      nil,
		HostFaultUIAppTooLarge:                  nil,
		HostFaultUIAppNotJSON:                   nil,
		HostFaultUIAppID:                        nil,
		HostFaultUIAppInvalid:                   nil,
		HostFaultUIAppCollides:                  nil,
		HostFaultUIAppLimit:                     nil,
		HostFaultUIAppExists:                    nil,
		HostFaultUIAppMissing:                   nil,
		HostFaultUIAppRevisionStale:             nil,
		HostFaultUIAppNoPerson:                  nil,
		HostFaultEnvKey:                         nil,
		HostFaultEnvValue:                       nil,
		HostFaultEnvValueTooLong:                nil,
		HostFaultEnvNoFile:                      nil,
		HostFaultEnvNoSuchKey:                   nil,
		HostFaultEnvNoSuchSecret:                nil,
		HostFaultSecretFromSession:              nil,
		HostFaultSettingsNoPlugin:               nil,
		HostFaultSettingsUndeclared:             nil,
		HostFaultSettingsNoEnv:                  nil,
		HostFaultSettingsNoValue:                nil,
		HostFaultSettingSecretName:              nil,
		HostFaultSettingRequired:                nil,
		HostFaultSettingURL:                     nil,
		HostFaultSettingNumber:                  nil,
		HostFaultSettingDuration:                nil,
		HostFaultSettingBool:                    nil,
		HostFaultSettingChoice:                  nil,
		HostFaultSessionOriginForged:            nil,
		HostFaultSessionOriginUnknown:           nil,
		HostFaultEnvRequestOutside:              nil,
		HostFaultEnvRequestUnheard:              nil,
		HostFaultEnvQuote:                       nil,
		HostFaultSelfToolsSilent:                nil,
		HostFaultSourceNotSet:                   nil,
		HostFaultWorktreeSubcommand:             nil,
		HostFaultWorktreeMaterializeRequired:    nil,
		HostFaultSeedTimeout:                    nil,
		HostFaultSeedArchivedSession:            nil,
		HostFaultSeedRefusedBudget:              nil,
		HostFaultSeedAbandoned:                  nil,
		HostFaultNoBackendPlugin:                nil,
		HostFaultDefaultBackendUnset:            nil,
		HostFaultHostNoneRegistered:             nil,
		HostFaultGatewayOnlyNoModel:             nil,
		HostFaultFanoutNoTasks:                  nil,
		HostFaultRouteEmptyTask:                 nil,
		HostFaultRouteNoAgent:                   nil,
		HostFaultSealExpectedPositive:           nil,
		HostFaultDiscoveryNoAnswer:              nil,
		HostFaultCacheLockBusy:                  nil,
		HostFaultLockNotOwned:                   nil,
		HostFaultLockSymlink:                    nil,
		HostFaultLockUnsupportedPlatform:        nil,
		HostFaultNoPendingChoice:                nil,
		HostFaultHandoffTargets:                 nil,
		HostFaultHandoffAgentTargets:            nil,
		HostFaultHandoffAgentHost:               nil,
		HostFaultHandoffNoSource:                nil,
		HostFaultHandoffBusy:                    nil,
		HostFaultHandoffQuota:                   nil,
		HostFaultShellRefused:                   nil,
		HostFaultProxyUnknownChannel:            nil,
		HostFaultTerminalRunMissing:             nil,
		HostFaultTerminalRunOrphan:              nil,
		HostFaultProxyDaemonAbsent:              nil,
		HostFaultProxyDialFailed:                nil,
		HostFaultProxyUnsupportedPlatform:       nil,
		HostFaultProxyNoHalfClose:               nil,
		HostFaultDaemonEventsUnreachable:        nil,
		HostFaultDaemonInstanceUnrecorded:       nil,
		HostFaultNoRuntimeDir:                   nil,
		HostFaultHubClosed:                      nil,
		HostFaultBackstageLimit:                 nil,
		HostFaultDelegatePostureEscalation:      nil,
		HostFaultStillStopping:                  nil,
		HostFaultSocketTaken:                    nil,
		HostFaultEmptyShellCommand:              nil,
		HostFaultUnknownShellSession:            nil,
		HostFaultRemoteShellSession:             nil,
		HostFaultAccessRefusalTextUnavailable:   nil,
		HostFaultUnknownRoleRefusal:             {ParamCommand, ParamName},
	}
}
