package clitext

import (
	"maps"
	"slices"
)

const (
	HostFaultConversationAccount          Key = "cli.host.fault.conversation_account"
	HostFaultConversationFork             Key = "cli.host.fault.conversation_fork"
	HostFaultConversationRestore          Key = "cli.host.fault.conversation_restore"
	HostFaultScopeConflict                Key = "cli.host.fault.scope_conflict"
	HostFaultNoRiskModel                  Key = "cli.host.fault.no_risk_model"
	HostFaultAnnounceDisabled             Key = "cli.host.fault.announce_disabled"
	HostFaultAnnounceNoDirect             Key = "cli.host.fault.announce_no_direct"
	HostFaultAnnounceNoAddress            Key = "cli.host.fault.announce_no_address"
	HostFaultAnnounceStart                Key = "cli.host.fault.announce_start"
	HostFaultAnnounceStopped              Key = "cli.host.fault.announce_stopped"
	HostFaultRiskUnreadable               Key = "cli.host.fault.risk_unreadable"
	HostFaultWhatInvalid                  Key = "cli.host.fault.what_invalid"
	HostFaultDaemonRequired               Key = "cli.host.fault.daemon_required"
	HostFaultStateLockBusy                Key = "cli.host.fault.state_lock_busy"
	HostFaultRewindNeedsDaemon            Key = "cli.host.fault.rewind_needs_daemon"
	HostFaultForkNeedsDaemon              Key = "cli.host.fault.fork_needs_daemon"
	HostFaultKeysVaultName                Key = "cli.host.fault.keys_vault_name"
	HostFaultKeyVault                     Key = "cli.host.fault.key_vault"
	HostFaultVaultUnknownVersion          Key = "cli.host.fault.vault_unknown_version"
	HostFaultVaultKeyAbsent               Key = "cli.host.fault.vault_key_absent"
	HostFaultVaultKeyringTimeout          Key = "cli.host.fault.vault_keyring_timeout"
	HostFaultVaultKeyFileOpen             Key = "cli.host.fault.vault_key_file_open"
	HostFaultVaultKeyNotRegular           Key = "cli.host.fault.vault_key_not_regular"
	HostFaultVaultKeyLength               Key = "cli.host.fault.vault_key_length"
	HostFaultVaultKeyEncoding             Key = "cli.host.fault.vault_key_encoding"
	HostFaultNatsNeedsTlsUrl              Key = "cli.host.fault.nats_needs_tls_url"
	HostFaultNatsUrlNamesNoServer         Key = "cli.host.fault.nats_url_names_no_server"
	HostFaultVaultLocked                  Key = "cli.host.fault.vault_locked"
	HostFaultVaultEmptySecret             Key = "cli.host.fault.vault_empty_secret"
	HostFaultVaultNotFound                Key = "cli.host.fault.vault_not_found"
	HostFaultVaultBadName                 Key = "cli.host.fault.vault_bad_name"
	HostFaultVaultNothingToRotate         Key = "cli.host.fault.vault_nothing_to_rotate"
	HostFaultVaultWriteInProgress         Key = "cli.host.fault.vault_write_in_progress"
	HostFaultVaultNotPostQuantum          Key = "cli.host.fault.vault_not_post_quantum"
	HostFaultVaultBadRecipient            Key = "cli.host.fault.vault_bad_recipient"
	HostFaultVaultExportTooLarge          Key = "cli.host.fault.vault_export_too_large"
	HostFaultVaultExportWrite             Key = "cli.host.fault.vault_export_write"
	HostFaultVaultExportExists            Key = "cli.host.fault.vault_export_exists"
	HostFaultTurnInFlight                 Key = "cli.host.fault.turn_in_flight"
	HostFaultCheckpointNumber             Key = "cli.host.fault.checkpoint_number"
	HostFaultNotCheckpointable            Key = "cli.host.fault.not_checkpointable"
	HostFaultForkNoWorktree               Key = "cli.host.fault.fork_no_worktree"
	HostFaultCompactUnsupported           Key = "cli.host.fault.compact_unsupported"
	HostFaultBridgeGone                   Key = "cli.host.fault.bridge_gone"
	HostFaultHistoryTimeout               Key = "cli.host.fault.history_timeout"
	HostFaultCompactionTimeout            Key = "cli.host.fault.compaction_timeout"
	HostFaultTurnQueueFull                Key = "cli.host.fault.turn_queue_full"
	HostFaultTurnQueueFullAfterSend       Key = "cli.host.fault.turn_queue_full_after_send"
	HostFaultDemuxStopped                 Key = "cli.host.fault.demux_stopped"
	HostFaultContextBusy                  Key = "cli.host.fault.context_busy"
	HostFaultTooManyEdits                 Key = "cli.host.fault.too_many_edits"
	HostFaultTailnetPort                  Key = "cli.host.fault.tailnet_port"
	HostFaultHealthNotReady               Key = "cli.host.fault.health_not_ready"
	HostFaultNoCompactorFactory           Key = "cli.host.fault.no_compactor_factory"
	HostFaultNilCompactor                 Key = "cli.host.fault.nil_compactor"
	HostFaultNoCompactorPlugin            Key = "cli.host.fault.no_compactor_plugin"
	HostFaultCompactQueueFull             Key = "cli.host.fault.compact_queue_full"
	HostFaultWarningAbandoned             Key = "cli.host.fault.warning_abandoned"
	HostFaultWarningLate                  Key = "cli.host.fault.warning_late"
	HostFaultRequestNameMissing           Key = "cli.host.fault.request_name_missing"
	HostFaultApproveRuleUsesRules         Key = "cli.host.fault.approve_rule_uses_rules"
	HostFaultApproveAskUnauthenticated    Key = "cli.host.fault.approve_ask_unauthenticated"
	HostFaultMcpHeaderUnauthenticated     Key = "cli.host.fault.mcp_header_unauthenticated"
	HostFaultMcpHeaderNotYours            Key = "cli.host.fault.mcp_header_not_yours"
	HostFaultMcpHeaderUnavailable         Key = "cli.host.fault.mcp_header_unavailable"
	HostFaultMcpHeaderNoDaemon            Key = "cli.host.fault.mcp_header_no_daemon"
	HostFaultSeedWithoutApprovalDesk      Key = "cli.host.fault.seed_without_approval_desk"
	HostFaultUsageEmptyValue              Key = "cli.host.fault.usage_empty_value"
	HostFaultMemoryLocateUnsupported      Key = "cli.host.fault.memory_locate_unsupported"
	HostFaultMemoryForgetUnsupported      Key = "cli.host.fault.memory_forget_unsupported"
	HostFaultCommandSocketEmpty           Key = "cli.host.fault.command_socket_empty"
	HostFaultProtocolMismatch             Key = "cli.host.fault.protocol_mismatch"
	HostFaultEventProtocolMismatch        Key = "cli.host.fault.event_protocol_mismatch"
	HostFaultNoGatewayPlugin              Key = "cli.host.fault.no_gateway_plugin"
	HostFaultGatewayFactoryEmpty          Key = "cli.host.fault.gateway_factory_empty"
	HostFaultHostNameMissing              Key = "cli.host.fault.host_name_missing"
	HostFaultLocalHostReserved            Key = "cli.host.fault.local_host_reserved"
	HostFaultNoMemoryPlugin               Key = "cli.host.fault.no_memory_plugin"
	HostFaultPrincipalMissing             Key = "cli.host.fault.principal_missing"
	HostFaultPrincipalExample             Key = "cli.host.fault.principal_example"
	HostFaultLocalPrincipalRole           Key = "cli.host.fault.local_principal_role"
	HostFaultUiProfileTooLarge            Key = "cli.host.fault.ui_profile_too_large"
	HostFaultUiProfileNotJson             Key = "cli.host.fault.ui_profile_not_json"
	HostFaultUiProfileNoPerson            Key = "cli.host.fault.ui_profile_no_person"
	HostFaultUiProfileRevisionStale       Key = "cli.host.fault.ui_profile_revision_stale"
	HostFaultUiCatalog                    Key = "cli.host.fault.ui_catalog"
	HostFaultUiAppTooLarge                Key = "cli.host.fault.ui_app_too_large"
	HostFaultUiAppNotJson                 Key = "cli.host.fault.ui_app_not_json"
	HostFaultUiAppId                      Key = "cli.host.fault.ui_app_id"
	HostFaultUiAppInvalid                 Key = "cli.host.fault.ui_app_invalid"
	HostFaultUiAppCollides                Key = "cli.host.fault.ui_app_collides"
	HostFaultUiAppLimit                   Key = "cli.host.fault.ui_app_limit"
	HostFaultUiAppExists                  Key = "cli.host.fault.ui_app_exists"
	HostFaultUiAppMissing                 Key = "cli.host.fault.ui_app_missing"
	HostFaultUiAppRevisionStale           Key = "cli.host.fault.ui_app_revision_stale"
	HostFaultUiAppNoPerson                Key = "cli.host.fault.ui_app_no_person"
	HostFaultEnvKey                       Key = "cli.host.fault.env_key"
	HostFaultEnvValue                     Key = "cli.host.fault.env_value"
	HostFaultEnvValueTooLong              Key = "cli.host.fault.env_value_too_long"
	HostFaultEnvNoFile                    Key = "cli.host.fault.env_no_file"
	HostFaultEnvNoSuchKey                 Key = "cli.host.fault.env_no_such_key"
	HostFaultEnvNoSuchSecret              Key = "cli.host.fault.env_no_such_secret"
	HostFaultSecretFromSession            Key = "cli.host.fault.secret_from_session"
	HostFaultSettingsNoPlugin             Key = "cli.host.fault.settings_no_plugin"
	HostFaultSettingsUndeclared           Key = "cli.host.fault.settings_undeclared"
	HostFaultSettingsNoEnv                Key = "cli.host.fault.settings_no_env"
	HostFaultSettingsNoValue              Key = "cli.host.fault.settings_no_value"
	HostFaultSettingsSession              Key = "cli.host.fault.settings_session"
	HostFaultSettingSecretName            Key = "cli.host.fault.setting_secret_name"
	HostFaultSettingRequired              Key = "cli.host.fault.setting_required"
	HostFaultSettingUrl                   Key = "cli.host.fault.setting_url"
	HostFaultSettingNumber                Key = "cli.host.fault.setting_number"
	HostFaultSettingDuration              Key = "cli.host.fault.setting_duration"
	HostFaultSettingBool                  Key = "cli.host.fault.setting_bool"
	HostFaultSettingChoice                Key = "cli.host.fault.setting_choice"
	HostFaultSessionOriginForged          Key = "cli.host.fault.session_origin_forged"
	HostFaultEnvRequestOutside            Key = "cli.host.fault.env_request_outside"
	HostFaultEnvRequestUnheard            Key = "cli.host.fault.env_request_unheard"
	HostFaultEnvQuote                     Key = "cli.host.fault.env_quote"
	HostFaultSelfToolsSilent              Key = "cli.host.fault.self_tools_silent"
	HostFaultSourceNotSet                 Key = "cli.host.fault.source_not_set"
	HostFaultWorktreeSubcommand           Key = "cli.host.fault.worktree_subcommand"
	HostFaultWorktreeMaterializeRequired  Key = "cli.host.fault.worktree_materialize_required"
	HostFaultWorktreeSessionsRead         Key = "cli.host.fault.worktree_sessions_read"
	HostFaultSeedTimeout                  Key = "cli.host.fault.seed_timeout"
	HostFaultSeedArchivedSession          Key = "cli.host.fault.seed_archived_session"
	HostFaultNoBackendPlugin              Key = "cli.host.fault.no_backend_plugin"
	HostFaultDefaultBackendUnset          Key = "cli.host.fault.default_backend_unset"
	HostFaultHostNoneRegistered           Key = "cli.host.fault.host_none_registered"
	HostFaultGatewayOnlyNoModel           Key = "cli.host.fault.gateway_only_no_model"
	HostFaultFanoutNoTasks                Key = "cli.host.fault.fanout_no_tasks"
	HostFaultRouteEmptyTask               Key = "cli.host.fault.route_empty_task"
	HostFaultRouteNoAgent                 Key = "cli.host.fault.route_no_agent"
	HostFaultSealExpectedPositive         Key = "cli.host.fault.seal_expected_positive"
	HostFaultDiscoveryNoAnswer            Key = "cli.host.fault.discovery_no_answer"
	HostFaultCacheLockBusy                Key = "cli.host.fault.cache_lock_busy"
	HostFaultLockNotOwned                 Key = "cli.host.fault.lock_not_owned"
	HostFaultLockSymlink                  Key = "cli.host.fault.lock_symlink"
	HostFaultLockUnsupportedPlatform      Key = "cli.host.fault.lock_unsupported_platform"
	HostFaultNoPendingChoice              Key = "cli.host.fault.no_pending_choice"
	HostFaultHandoffTargets               Key = "cli.host.fault.handoff_targets"
	HostFaultHandoffAgentTargets          Key = "cli.host.fault.handoff_agent_targets"
	HostFaultHandoffAgentHost             Key = "cli.host.fault.handoff_agent_host"
	HostFaultHandoffNoCreate              Key = "cli.host.fault.handoff_no_create"
	HostFaultHandoffNoSource              Key = "cli.host.fault.handoff_no_source"
	HostFaultHandoffBusy                  Key = "cli.host.fault.handoff_busy"
	HostFaultHandoffQuota                 Key = "cli.host.fault.handoff_quota"
	HostFaultShellRefused                 Key = "cli.host.fault.shell_refused"
	HostFaultProxyUnknownChannel          Key = "cli.host.fault.proxy_unknown_channel"
	HostFaultProxyDaemonAbsent            Key = "cli.host.fault.proxy_daemon_absent"
	HostFaultProxyDialFailed              Key = "cli.host.fault.proxy_dial_failed"
	HostFaultProxyUnsupportedPlatform     Key = "cli.host.fault.proxy_unsupported_platform"
	HostFaultProxyNoHalfClose             Key = "cli.host.fault.proxy_no_half_close"
	HostFaultDaemonEventsUnreachable      Key = "cli.host.fault.daemon_events_unreachable"
	HostFaultDaemonInstanceUnrecorded     Key = "cli.host.fault.daemon_instance_unrecorded"
	HostFaultNoRuntimeDir                 Key = "cli.host.fault.no_runtime_dir"
	HostFaultIssueWebhookStopped          Key = "cli.host.fault.issue_webhook_stopped"
	HostFaultIssueWebhookUndeclared       Key = "cli.host.fault.issue_webhook_undeclared"
	HostFaultOrphanClaimRelease           Key = "cli.host.fault.orphan_claim_release"
	HostFaultHubClosed                    Key = "cli.host.fault.hub_closed"
	HostFaultSeedTimedOut                 Key = "cli.host.fault.seed_timed_out"
	HostFaultStillStopping                Key = "cli.host.fault.still_stopping"
	HostFaultInstanceLocked               Key = "cli.host.fault.instance_locked"
	HostFaultSocketTaken                  Key = "cli.host.fault.socket_taken"
	HostFaultEmptyShellCommand            Key = "cli.host.fault.empty_shell_command"
	HostFaultUnknownShellSession          Key = "cli.host.fault.unknown_shell_session"
	HostFaultRemoteShellSession           Key = "cli.host.fault.remote_shell_session"
	HostFaultAccessRefusalTextUnavailable Key = "cli.host.fault.access_refusal_text_unavailable"
)

func HostErrorKeys() []Key {
	return slices.Sorted(maps.Keys(hostErrKeys()))
}

func hostErrKeys() map[Key][]string {
	return map[Key][]string{
		HostFaultConversationAccount:          nil,
		HostFaultConversationFork:             nil,
		HostFaultConversationRestore:          nil,
		HostFaultScopeConflict:                nil,
		HostFaultNoRiskModel:                  nil,
		HostFaultAnnounceDisabled:             nil,
		HostFaultAnnounceNoDirect:             nil,
		HostFaultAnnounceNoAddress:            nil,
		HostFaultAnnounceStart:                nil,
		HostFaultAnnounceStopped:              nil,
		HostFaultRiskUnreadable:               nil,
		HostFaultWhatInvalid:                  nil,
		HostFaultDaemonRequired:               nil,
		HostFaultUnsupportedLang:              nil,
		HostFaultStateLockBusy:                nil,
		HostFaultRewindNeedsDaemon:            nil,
		HostFaultForkNeedsDaemon:              nil,
		HostFaultKeysVaultName:                nil,
		HostFaultKeyVault:                     nil,
		HostFaultVaultUnknownVersion:          nil,
		HostFaultVaultKeyAbsent:               nil,
		HostFaultVaultKeyringTimeout:          nil,
		HostFaultVaultKeyFileOpen:             nil,
		HostFaultVaultKeyNotRegular:           nil,
		HostFaultVaultKeyLength:               nil,
		HostFaultVaultKeyEncoding:             nil,
		HostFaultNatsNeedsTlsUrl:              nil,
		HostFaultNatsUrlNamesNoServer:         nil,
		HostFaultVaultLocked:                  nil,
		HostFaultVaultEmptySecret:             nil,
		HostFaultVaultNotFound:                nil,
		HostFaultVaultBadName:                 nil,
		HostFaultVaultNothingToRotate:         nil,
		HostFaultVaultWriteInProgress:         nil,
		HostFaultVaultNotPostQuantum:          nil,
		HostFaultVaultBadRecipient:            nil,
		HostFaultVaultExportTooLarge:          nil,
		HostFaultVaultExportWrite:             nil,
		HostFaultVaultExportExists:            nil,
		HostFaultTurnInFlight:                 nil,
		HostFaultCheckpointNumber:             nil,
		HostFaultNotCheckpointable:            nil,
		HostFaultForkNoWorktree:               nil,
		HostFaultCompactUnsupported:           nil,
		HostFaultBridgeGone:                   nil,
		HostFaultHistoryTimeout:               nil,
		HostFaultCompactionTimeout:            nil,
		HostFaultTurnQueueFull:                nil,
		HostFaultTurnQueueFullAfterSend:       nil,
		HostFaultDemuxStopped:                 nil,
		HostFaultContextBusy:                  nil,
		HostFaultTooManyEdits:                 nil,
		HostFaultTailnetPort:                  nil,
		HostFaultHealthNotReady:               nil,
		HostFaultNoCompactorFactory:           nil,
		HostFaultNilCompactor:                 nil,
		HostFaultNoCompactorPlugin:            nil,
		HostFaultCompactQueueFull:             nil,
		HostFaultWarningAbandoned:             nil,
		HostFaultWarningLate:                  nil,
		HostFaultRequestNameMissing:           nil,
		HostFaultApproveModeUsage:             {ParamModes},
		HostFaultApproveModeUnknown:           {ParamMode, ParamModes},
		HostFaultApproveRuleUsesRules:         nil,
		HostFaultApproveAskUnauthenticated:    nil,
		HostFaultMcpHeaderUnauthenticated:     nil,
		HostFaultMcpHeaderNotYours:            nil,
		HostFaultMcpHeaderUnavailable:         nil,
		HostFaultMcpHeaderNoDaemon:            nil,
		HostFaultSeedWithoutApprovalDesk:      nil,
		HostFaultUsageEmptyValue:              nil,
		HostFaultMemoryLocateUnsupported:      nil,
		HostFaultMemoryForgetUnsupported:      nil,
		HostFaultCommandSocketEmpty:           nil,
		HostFaultProtocolMismatch:             nil,
		HostFaultEventProtocolMismatch:        nil,
		HostFaultNoGatewayPlugin:              nil,
		HostFaultGatewayFactoryEmpty:          nil,
		HostFaultHostNameMissing:              nil,
		HostFaultLocalHostReserved:            nil,
		HostFaultNoMemoryPlugin:               nil,
		HostFaultPrincipalMissing:             nil,
		HostFaultPrincipalExample:             nil,
		HostFaultLocalPrincipalRole:           nil,
		HostFaultUiProfileTooLarge:            nil,
		HostFaultUiProfileNotJson:             nil,
		HostFaultUiProfileNoPerson:            nil,
		HostFaultUiProfileRevisionStale:       nil,
		HostFaultUiCatalog:                    nil,
		HostFaultUiAppTooLarge:                nil,
		HostFaultUiAppNotJson:                 nil,
		HostFaultUiAppId:                      nil,
		HostFaultUiAppInvalid:                 nil,
		HostFaultUiAppCollides:                nil,
		HostFaultUiAppLimit:                   nil,
		HostFaultUiAppExists:                  nil,
		HostFaultUiAppMissing:                 nil,
		HostFaultUiAppRevisionStale:           nil,
		HostFaultUiAppNoPerson:                nil,
		HostFaultEnvKey:                       nil,
		HostFaultEnvValue:                     nil,
		HostFaultEnvValueTooLong:              nil,
		HostFaultEnvNoFile:                    nil,
		HostFaultEnvNoSuchKey:                 nil,
		HostFaultEnvNoSuchSecret:              nil,
		HostFaultSecretFromSession:            nil,
		HostFaultSettingsNoPlugin:             nil,
		HostFaultSettingsUndeclared:           nil,
		HostFaultSettingsNoEnv:                nil,
		HostFaultSettingsNoValue:              nil,
		HostFaultSettingsSession:              nil,
		HostFaultSettingSecretName:            nil,
		HostFaultSettingRequired:              nil,
		HostFaultSettingUrl:                   nil,
		HostFaultSettingNumber:                nil,
		HostFaultSettingDuration:              nil,
		HostFaultSettingBool:                  nil,
		HostFaultSettingChoice:                nil,
		HostFaultSessionOriginForged:          nil,
		HostFaultEnvRequestOutside:            nil,
		HostFaultEnvRequestUnheard:            nil,
		HostFaultEnvQuote:                     nil,
		HostFaultSelfToolsSilent:              nil,
		HostFaultSourceNotSet:                 nil,
		HostFaultWorktreeSubcommand:           nil,
		HostFaultWorktreeMaterializeRequired:  nil,
		HostFaultWorktreeSessionsRead:         nil,
		HostFaultSeedTimeout:                  nil,
		HostFaultSeedArchivedSession:          nil,
		HostFaultNoBackendPlugin:              nil,
		HostFaultDefaultBackendUnset:          nil,
		HostFaultHostNoneRegistered:           nil,
		HostFaultGatewayOnlyNoModel:           nil,
		HostFaultFanoutNoTasks:                nil,
		HostFaultRouteEmptyTask:               nil,
		HostFaultRouteNoAgent:                 nil,
		HostFaultSealExpectedPositive:         nil,
		HostFaultDiscoveryNoAnswer:            nil,
		HostFaultCacheLockBusy:                nil,
		HostFaultLockNotOwned:                 nil,
		HostFaultLockSymlink:                  nil,
		HostFaultLockUnsupportedPlatform:      nil,
		HostFaultNoPendingChoice:              nil,
		HostFaultHandoffTargets:               nil,
		HostFaultHandoffAgentTargets:          nil,
		HostFaultHandoffAgentHost:             nil,
		HostFaultHandoffNoCreate:              nil,
		HostFaultHandoffNoSource:              nil,
		HostFaultHandoffBusy:                  nil,
		HostFaultHandoffQuota:                 nil,
		HostFaultShellRefused:                 nil,
		HostFaultProxyUnknownChannel:          nil,
		HostFaultProxyDaemonAbsent:            nil,
		HostFaultProxyDialFailed:              nil,
		HostFaultProxyUnsupportedPlatform:     nil,
		HostFaultProxyNoHalfClose:             nil,
		HostFaultDaemonEventsUnreachable:      nil,
		HostFaultDaemonInstanceUnrecorded:     nil,
		HostFaultNoRuntimeDir:                 nil,
		HostFaultIssueWebhookStopped:          nil,
		HostFaultIssueWebhookUndeclared:       nil,
		HostFaultOrphanClaimRelease:           nil,
		HostFaultHubClosed:                    nil,
		HostFaultSeedTimedOut:                 nil,
		HostFaultStillStopping:                nil,
		HostFaultInstanceLocked:               nil,
		HostFaultSocketTaken:                  nil,
		HostFaultEmptyShellCommand:            nil,
		HostFaultUnknownShellSession:          nil,
		HostFaultRemoteShellSession:           nil,
		HostFaultAccessRefusalTextUnavailable: nil,
	}
}
