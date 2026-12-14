package host

import (
	"context"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/internal/filelock"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/usage"
	"github.com/Herrscherd/herrscher/core/vault"
)

type localizedHostError struct {
	text  string
	cause error
}

func (e localizedHostError) Error() string { return e.text }

func (e localizedHostError) Unwrap() error { return e.cause }

func (localizedHostError) Phrased() {}

type hostErrorKey struct {
	sentinel error
	key      string
	params   clitext.Params
}

func hostErrorKeys() []hostErrorKey {
	return []hostErrorKey{
		{errLedgerEntryWithoutToken, clitext.HostFaultLedgerWithoutToken, nil},
		{contracts.ErrPeerAbsent, clitext.HostFaultPeerAbsent, nil},
		{contracts.ErrPeerNotPermitted, clitext.HostFaultPeerNotPermitted, nil},
		{errConnectorProposalName, clitext.HostFaultConnectorProposalName, nil},
		{errConnectorProposalMissing, clitext.HostFaultConnectorProposalMissing, nil},
		{errConnectorProposalOperation, clitext.HostFaultConnectorProposalOperation, nil},
		{errConnectorProposalsRead, clitext.HostFaultConnectorProposalsRead, nil},
		{errConnectorProposalsWrite, clitext.HostFaultConnectorProposalsWrite, nil},
		{errConnectorProposalBusy, clitext.HostFaultConnectorProposalBusy, nil},
		{errLinkUnrecorded, clitext.HostFaultLinkUnrecorded, nil},
		{errSessionCloseUnrecorded, clitext.HostFaultSessionCloseUnrecorded, nil},
		{errSessionCloseInProgress, clitext.HostFaultSessionCloseInProgress, nil},
		{errSessionWorkdirGone, clitext.HostFaultSessionWorkdirGone, nil},
		{errSessionWatchLocalOnly, clitext.HostFaultSessionWatchLocalOnly, nil},
		{errConnectionTokenVendor, clitext.HostFaultConnectionAuthVendor, nil},
		{errConnectionTokenEmpty, clitext.HostFaultConnectionBlankInput, nil},
		{errConnectionLimit, clitext.HostFaultConnectionLimit, nil},
		{errConnectionLimitMaximum, clitext.HostFaultConnectionLimitMaximum, nil},
		{connectors.ErrUnknownPrincipal, clitext.HostFaultUnknownPrincipal, nil},
		{connectors.ErrNoIncarnation, clitext.HostFaultNoIncarnation, nil},
		{ErrSignInConnectorMissing, clitext.HostFaultSignInConnectorMissing, nil},
		{errSignInKindMissing, clitext.HostFaultSignInKindMissing, nil},
		{errMCPSessionName, clitext.MCPErrSessionName, nil},
		{config.ErrKeysVaultName, "cli.host.fault.keys_vault_name", nil},
		{keyproxy.ErrKeyVault, "cli.host.fault.key_vault", nil},
		{vault.ErrUnknownVersion, "cli.host.fault.vault_unknown_version", nil},
		{vault.ErrKeyAbsent, "cli.host.fault.vault_key_absent", nil},
		{vault.ErrKeyringTimeout, "cli.host.fault.vault_keyring_timeout", nil},
		{vault.ErrKeyFileOpen, "cli.host.fault.vault_key_file_open", nil},
		{vault.ErrKeyNotRegular, "cli.host.fault.vault_key_not_regular", nil},
		{vault.ErrKeyLength, "cli.host.fault.vault_key_length", nil},
		{vault.ErrKeyEncoding, "cli.host.fault.vault_key_encoding", nil},
		{vault.ErrLocked, "cli.host.fault.vault_locked", nil},
		{vault.ErrEmptySecret, "cli.host.fault.vault_empty_secret", nil},
		{vault.ErrNotFound, "cli.host.fault.vault_not_found", nil},
		{vault.ErrBadName, "cli.host.fault.vault_bad_name", nil},
		{vault.ErrNothingToRotate, "cli.host.fault.vault_nothing_to_rotate", nil},
		{vault.ErrWriteInProgress, "cli.host.fault.vault_write_in_progress", nil},
		{vault.ErrNotPostQuantum, "cli.host.fault.vault_not_post_quantum", nil},
		{vault.ErrBadRecipient, "cli.host.fault.vault_bad_recipient", nil},
		{vault.ErrExportTooLarge, "cli.host.fault.vault_export_too_large", nil},
		{vault.ErrExportWrite, "cli.host.fault.vault_export_write", nil},
		{vault.ErrExportExists, "cli.host.fault.vault_export_exists", nil},
		{errConversationAccount, "cli.host.fault.conversation_account", nil},
		{errConversationFork, "cli.host.fault.conversation_fork", nil},
		{errConversationRestore, "cli.host.fault.conversation_restore", nil},
		{errScopeConflict, "cli.host.fault.scope_conflict", nil},
		{errNoRiskModel, "cli.host.fault.no_risk_model", nil},
		{errAnnounceDisabled, "cli.host.fault.announce_disabled", nil},
		{errAnnounceNoDirect, "cli.host.fault.announce_no_direct", nil},
		{errAnnounceNoAddress, "cli.host.fault.announce_no_address", nil},
		{errAnnounceStart, "cli.host.fault.announce_start", nil},
		{ErrNATSNeedsTLSURL, "cli.host.fault.nats_needs_tls_url", nil},
		{ErrNATSURLNamesNoServer, "cli.host.fault.nats_url_names_no_server", nil},
		{errAnnounceStopped, "cli.host.fault.announce_stopped", nil},
		{errRiskUnreadable, "cli.host.fault.risk_unreadable", clitext.Params{clitext.ParamChoices: clitext.Choices(riskNames())}},
		{errWhatInvalid, "cli.host.fault.what_invalid", clitext.Params{clitext.ParamChoices: clitext.Choices(whatValues())}},
		{errRewindNeedsDaemon, "cli.host.fault.rewind_needs_daemon", nil},
		{errForkNeedsDaemon, "cli.host.fault.fork_needs_daemon", nil},
		{errTurnInFlight, "cli.host.fault.turn_in_flight", nil},
		{errCheckpointNumber, "cli.host.fault.checkpoint_number", nil},
		{errNotCheckpointable, "cli.host.fault.not_checkpointable", nil},
		{errForkNoWorktree, "cli.host.fault.fork_no_worktree", nil},
		{errCompactUnsupported, "cli.host.fault.compact_unsupported", nil},
		{errBridgeGone, "cli.host.fault.bridge_gone", nil},
		{errHistoryTimeout, "cli.host.fault.history_timeout", nil},
		{errCompactionTimeout, "cli.host.fault.compaction_timeout", nil},
		{errTurnQueueFull, "cli.host.fault.turn_queue_full", nil},
		{errTurnQueueFullAfterSend, "cli.host.fault.turn_queue_full_after_send", nil},
		{errDemuxStopped, "cli.host.fault.demux_stopped", nil},
		{errContextBusy, "cli.host.fault.context_busy", nil},
		{errTooManyEdits, "cli.host.fault.too_many_edits", nil},
		{errTailnetPort, "cli.host.fault.tailnet_port", nil},
		{errHealthNotReady, "cli.host.fault.health_not_ready", nil},
		{errNoCompactorFactory, "cli.host.fault.no_compactor_factory", nil},
		{errNilCompactor, "cli.host.fault.nil_compactor", nil},
		{errNoCompactorPlugin, "cli.host.fault.no_compactor_plugin", nil},
		{errCompactQueueFull, "cli.host.fault.compact_queue_full", nil},
		{errWarningAbandoned, "cli.host.fault.warning_abandoned", nil},
		{errWarningLate, "cli.host.fault.warning_late", nil},
		{errRequestNameMissing, "cli.host.fault.request_name_missing", nil},
		{errApproveRuleUsesRules, "cli.host.fault.approve_rule_uses_rules", nil},
		{errApproveAskUnauthenticated, "cli.host.fault.approve_ask_unauthenticated", nil},
		{errMCPHeaderUnauthenticated, "cli.host.fault.mcp_header_unauthenticated", nil},
		{errMCPHeaderNotYours, "cli.host.fault.mcp_header_not_yours", nil},
		{errMCPHeaderUnavailable, "cli.host.fault.mcp_header_unavailable", nil},
		{errMCPHeaderNoDaemon, "cli.host.fault.mcp_header_no_daemon", nil},
		{errSeedWithoutApprovalDesk, "cli.host.fault.seed_without_approval_desk", nil},
		{errMemoryLocateUnsupported, "cli.host.fault.memory_locate_unsupported", nil},
		{errMemoryForgetUnsupported, "cli.host.fault.memory_forget_unsupported", nil},
		{errCommandSocketEmpty, "cli.host.fault.command_socket_empty", nil},
		{errProtocolMismatch, "cli.host.fault.protocol_mismatch", nil},
		{errEventProtocolMismatch, "cli.host.fault.event_protocol_mismatch", nil},
		{errDaemonRequired, "cli.host.fault.daemon_required", nil},
		{ErrStateLockBusy, "cli.host.fault.state_lock_busy", nil},
		{errNoGatewayPlugin, "cli.host.fault.no_gateway_plugin", nil},
		{errGatewayFactoryEmpty, "cli.host.fault.gateway_factory_empty", nil},
		{errHostNameMissing, "cli.host.fault.host_name_missing", nil},
		{errLocalHostReserved, "cli.host.fault.local_host_reserved", nil},
		{errNoMemoryPlugin, "cli.host.fault.no_memory_plugin", nil},
		{errPrincipalMissing, "cli.host.fault.principal_missing", nil},
		{errPrincipalExample, "cli.host.fault.principal_example", nil},
		{errLocalPrincipalRole, "cli.host.fault.local_principal_role", nil},
		{errUIProfileTooLarge, "cli.host.fault.ui_profile_too_large", nil},
		{errUIProfileNotJSON, "cli.host.fault.ui_profile_not_json", nil},
		{errUIProfileNoPerson, "cli.host.fault.ui_profile_no_person", nil},
		{errUIProfileRevisionStale, "cli.host.fault.ui_profile_revision_stale", nil},
		{errUICatalog, "cli.host.fault.ui_catalog", nil},
		{errUIAppTooLarge, "cli.host.fault.ui_app_too_large", nil},
		{errUIAppNotJSON, "cli.host.fault.ui_app_not_json", nil},
		{errUIAppID, "cli.host.fault.ui_app_id", nil},
		{errUIAppInvalid, "cli.host.fault.ui_app_invalid", nil},
		{errUIAppCollides, "cli.host.fault.ui_app_collides", nil},
		{errUIAppLimit, "cli.host.fault.ui_app_limit", nil},
		{errUIAppExists, "cli.host.fault.ui_app_exists", nil},
		{errUIAppMissing, "cli.host.fault.ui_app_missing", nil},
		{errUIAppRevisionStale, "cli.host.fault.ui_app_revision_stale", nil},
		{errUIAppNoPerson, "cli.host.fault.ui_app_no_person", nil},
		{errSourceNotSet, "cli.host.fault.source_not_set", nil},
		{errWorktreeSubcommand, "cli.host.fault.worktree_subcommand", nil},
		{errWorktreeMaterializeRequired, "cli.host.fault.worktree_materialize_required", nil},
		{errWorktreeSessionsRead, "cli.host.fault.worktree_sessions_read", nil},
		{errSeedTimeout, "cli.host.fault.seed_timeout", nil},
		{errSeedArchivedSession, "cli.host.fault.seed_archived_session", nil},
		{errNoBackendPlugin, "cli.host.fault.no_backend_plugin", nil},
		{errDefaultBackendUnset, "cli.host.fault.default_backend_unset", nil},
		{errHostNoneRegistered, "cli.host.fault.host_none_registered", nil},
		{errConnectorNameMissing, "cli.host.fault.connector_name_missing", nil},
		{errConnectorMixedForms, "cli.host.fault.connector_mixed_forms", nil},
		{errConnectorPruneTarget, "cli.host.fault.connector_prune_target", nil},
		{errConnectorAgentMissing, "cli.host.fault.connector_agent_missing", nil},
		{errConnectorLocalForbidden, "cli.host.fault.connector_local_forbidden", nil},
		{errConnectorAddOutside, "cli.host.fault.connector_add_outside", nil},
		{errConnectorAddParameter, "cli.host.fault.connector_add_parameter", nil},
		{errConnectorAddKind, "cli.host.fault.connector_add_kind", nil},
		{errConnectorAddValue, "cli.host.fault.connector_add_value", nil},
		{errConnectorAddFolder, "cli.host.fault.connector_add_folder", nil},
		{errConnectorSignInBusy, "cli.host.fault.connector_sign_in_busy", nil},
		{errConnectorSignInLate, "cli.host.fault.connector_sign_in_late", nil},
		{errConnectorSignInNowhere, "cli.host.fault.connector_sign_in_nowhere", nil},
		{errLinkUnconfirmed, "cli.host.fault.connector_sign_in_unconfirmed", nil},
		{errNoticeWithdrawPending, "cli.host.fault.notice_withdraw_pending", nil},
		{errConnectorAddSetting, "cli.host.fault.connector_add_setting", nil},
		{errGatewayOnlyNoModel, "cli.host.fault.gateway_only_no_model", nil},
		{errFanoutNoTasks, "cli.host.fault.fanout_no_tasks", nil},
		{errRouteEmptyTask, "cli.host.fault.route_empty_task", nil},
		{errRouteNoAgent, "cli.host.fault.route_no_agent", nil},
		{errSealExpectedPositive, "cli.host.fault.seal_expected_positive", nil},
		{errDiscoveryNoAnswer, "cli.host.fault.discovery_no_answer", nil},
		{errCacheLockBusy, "cli.host.fault.cache_lock_busy", nil},
		{filelock.ErrNotOwned, "cli.host.fault.lock_not_owned", nil},
		{filelock.ErrSymlink, "cli.host.fault.lock_symlink", nil},
		{filelock.ErrUnsupportedPlatform, "cli.host.fault.lock_unsupported_platform", nil},
		{errNoPendingChoice, "cli.host.fault.no_pending_choice", nil},
		{errHandoffTargets, "cli.host.fault.handoff_targets", nil},
		{errHandoffAgentTargets, "cli.host.fault.handoff_agent_targets", nil},
		{errHandoffAgentHost, "cli.host.fault.handoff_agent_host", nil},
		{errHandoffNoCreate, "cli.host.fault.handoff_no_create", nil},
		{errHandoffNoSource, "cli.host.fault.handoff_no_source", nil},
		{errHandoffBusy, "cli.host.fault.handoff_busy", nil},
		{errHandoffQuota, "cli.host.fault.handoff_quota", nil},
		{errShellRefused, "cli.host.fault.shell_refused", nil},
		{errDaemonEventsUnreachable, "cli.host.fault.daemon_events_unreachable", nil},
		{errDaemonInstanceUnrecorded, "cli.host.fault.daemon_instance_unrecorded", nil},
		{errProxyDaemonAbsent, "cli.host.fault.proxy_daemon_absent", nil},
		{errProxyDialFailed, "cli.host.fault.proxy_dial_failed", nil},
		{errProxyUnsupportedPlatform, "cli.host.fault.proxy_unsupported_platform", nil},
		{errProxyNoHalfClose, "cli.host.fault.proxy_no_half_close", nil},
		{errUnknownProxyChannel, "cli.host.fault.proxy_unknown_channel", nil},
		{errSocketTaken, "cli.host.fault.socket_taken", nil},
		{errInstanceLocked, "cli.host.fault.instance_locked", nil},
		{errNoRuntimeLayout, "cli.host.fault.no_runtime_dir", nil},
		{errIssueWebhookStopped, "cli.host.fault.issue_webhook_stopped", nil},
		{errWebhookUndeclared, "cli.host.fault.issue_webhook_undeclared", nil},
		{errOrphanClaimRelease, "cli.host.fault.orphan_claim_release", nil},
		{errHubClosed, "cli.host.fault.hub_closed", nil},
		{errSeedTimedOut, "cli.host.fault.seed_timed_out", nil},
		{supervisor.ErrStillStopping, "cli.host.fault.still_stopping", nil},
		{errEmptyShellCommand, "cli.host.fault.empty_shell_command", nil},
		{errUnknownShellSession, "cli.host.fault.unknown_shell_session", nil},
		{errRemoteShellSession, "cli.host.fault.remote_shell_session", nil},
		{errUnsupportedLang, "cli.host.fault.unsupported_lang", clitext.Params{clitext.ParamChoices: clitext.Choices(language.Settings())}},
		{usage.ErrEmptyValue, "cli.host.fault.usage_empty_value", nil},
		{errDeviceIDMissing, clitext.HostDeviceIDMissing, nil},
		{errDeviceCodeMissing, clitext.HostDeviceCodeMissing, nil},
		{errDeviceNeedsRoles, clitext.DeviceFaultNeedsRoles, nil},
		{errScopedAnswerRole, clitext.FaultScopedAnswerRole, nil},
		{errHumanAnswerRole, clitext.FaultHumanAnswerRole, nil},
		{errRoleNeedsLocal, clitext.FaultRoleNeedsLocal, nil},
		{errVerbUndeclared, clitext.FaultVerbUndeclared, nil},
		{errIdentityUnlinked, clitext.HostFaultIdentityUnlinked, nil},
		{errPersonNeedsOperator, clitext.HostFaultPersonOperator, nil},
		{errConnectionNoToken, clitext.HostFaultConnectionNoAuth, nil},
		{errTokenExhausted, clitext.HostFaultAuthExhausted, nil},
		{errTokenRefused, clitext.HostFaultAuthRefused, nil},
		{errConnectionNeedsOperator, clitext.HostFaultConnectionOperator, nil},
		{connectors.ErrUnknownEffect, clitext.HostFaultUnknownEffect, nil},
		{errConnectionRefMissing, clitext.HostFaultConnectionRefMissing, nil},
		{errOrgOperand, clitext.HostFaultOrgOperand, nil},
		{errOrgRoleWord, clitext.HostFaultOrgRoleWord, nil},
		{errOrgTargetWrong, clitext.HostFaultOrgTargetWrong, nil},
		{errOrgMemberOperand, clitext.HostFaultOrgMemberOperand, nil},
		{errConnectionMoveRight, clitext.HostFaultConnectionMove, nil},
		{errConnectionManaged, clitext.HostFaultConnectionManaged, nil},
		{errConnectionType, clitext.HostFaultConnectionType, nil},
		{errConnectionRight, clitext.HostFaultConnectionRight, nil},
		{errConnectionLogRight, clitext.HostFaultConnectionLogRight, nil},
		{errConnectionLogNone, clitext.HostConnectionLogNone, nil},
		{errConnectionNotShared, clitext.HostFaultConnectionNotShared, nil},
		{state.ErrConnectionNotMember, clitext.HostFaultConnectionNotMember, nil},
		{errAccessAsked, clitext.HostFaultAccessAsked, nil},
		{errAccessSessionScope, clitext.HostFaultAccessSession, nil},
		{errConnectionRequestLevel, clitext.HostFaultConnectionRequestLevel, clitext.Params{clitext.ParamChoices: clitext.Choices(connectionLevelNames())}},
		{errAccessDenied, clitext.HostFaultAccessDenied, nil},
		{errAccessNotOwner, clitext.HostFaultAccessNotOwner, nil},
		{errConnectionRawTokenLevel, clitext.HostFaultConnectionRawLevel, nil},
		{errConnectionShareTarget, clitext.HostFaultConnectionShareTarget, nil},
		{errConnectionShareLevel, clitext.HostFaultConnectionShareLevel, clitext.Params{clitext.ParamChoices: clitext.Choices(connectionLevelNames())}},
		{state.ErrShareKindUnsupported, clitext.HostFaultConnectionShareKind, nil},
		{state.ErrShareUnknown, clitext.HostFaultConnectionShareUnknown, nil},
		{state.ErrShareTargetUnknown, clitext.HostFaultConnectionShareTargetUnknown, nil},
		{errPersonIDMissing, clitext.HostFaultPersonIDMissing, nil},
		{errPersonIDInvalid, clitext.HostFaultPersonIDInvalid, nil},
		{errPersonIdentityBad, clitext.HostFaultPersonIdentityBad, nil},
		{errEnvKey, "cli.host.fault.env_key", nil},
		{errEnvValue, "cli.host.fault.env_value", nil},
		{errEnvValueTooLong, "cli.host.fault.env_value_too_long", nil},
		{errEnvNoFile, "cli.host.fault.env_no_file", nil},
		{errEnvNoSuchKey, "cli.host.fault.env_no_such_key", nil},
		{errEnvNoSuchSecret, "cli.host.fault.env_no_such_secret", nil},
		{errSecretSession, "cli.host.fault.secret_from_session", nil},
		{errSettingsNoPlugin, "cli.host.fault.settings_no_plugin", nil},
		{errSettingUndeclared, "cli.host.fault.settings_undeclared", nil},
		{errSettingNoEnv, "cli.host.fault.settings_no_env", nil},
		{errSettingNoValue, "cli.host.fault.settings_no_value", nil},
		{errSettingSession, "cli.host.fault.settings_session", nil},
		{errSettingSecretName, "cli.host.fault.setting_secret_name", nil},
		{errSettingRequired, "cli.host.fault.setting_required", nil},
		{errSettingURL, "cli.host.fault.setting_url", nil},
		{errSettingNumber, "cli.host.fault.setting_number", nil},
		{errSettingDuration, "cli.host.fault.setting_duration", nil},
		{errSettingBool, "cli.host.fault.setting_bool", nil},
		{errSettingChoice, "cli.host.fault.setting_choice", nil},
		{errSessionOriginForged, "cli.host.fault.session_origin_forged", nil},
		{errEnvRequestOutside, "cli.host.fault.env_request_outside", nil},
		{errEnvRequestUnheard, "cli.host.fault.env_request_unheard", nil},
		{errEnvQuote, "cli.host.fault.env_quote", nil},
		{errSelfToolsSilent, "cli.host.fault.self_tools_silent", nil},
		{errAccessRefusalTextUnavailable, "cli.host.fault.access_refusal_text_unavailable", nil},
		{errHostKeyMismatch, clitext.HostFaultKeyMismatch, nil},
		{errHostKeyChanged, clitext.HostFaultKeyChanged, nil},
		{errHostKeyPinMissing, clitext.HostFaultKeyPinMissing, nil},
		{errHostFull, clitext.HostFaultHostFull, nil},
		{errHostWaitLimit, clitext.HostFaultWaitLimit, nil},
		{errProjectNotAllowed, clitext.HostFaultProjectDenied, nil},
		{errProjectRoleTooLow, clitext.HostFaultProjectRole, nil},
		{errProjectHostDenied, clitext.HostFaultProjectHost, nil},
		{state.ErrCallerUnlinked, clitext.HostFaultCallerUnlinked, nil},
		{errMoveNoName, clitext.HostFaultMoveNoName, nil},
		{errMoveNoHost, clitext.HostFaultMoveNoHost, nil},
		{errMoveSameHost, clitext.HostFaultMoveSameHost, nil},
		{errMoveBusy, clitext.HostFaultMoveBusy, nil},
		{errMovePending, clitext.HostFaultMovePending, nil},
		{errMoveStopping, clitext.HostFaultMoveStopping, nil},
		{errMoveScratch, clitext.HostFaultMoveScratch, nil},
		{errMoveRunDir, clitext.HostFaultMoveRunDir, nil},
		{errMoveNotGit, clitext.HostFaultMoveNotGit, nil},
		{errMoveForeignPath, clitext.HostFaultMoveForeignPath, nil},
		{errMoveManifest, clitext.HostFaultMoveManifest, nil},
		{errMoveFailed, clitext.HostFaultMoveFailed, nil},
		{errMoveHandoffRefused, clitext.HostFaultMoveHandoffRefused, nil},
		{sessionmove.ErrNotWorktree, clitext.HostFaultMoveNotWorktree, nil},
		{sessionmove.ErrDigestMismatch, clitext.HostFaultMoveDigestMismatch, nil},
		{sessionmove.ErrBundleInvalid, clitext.HostFaultMoveBundleInvalid, nil},
		{sessionmove.ErrHeadMismatch, clitext.HostFaultMoveHeadMismatch, nil},
		{sessionmove.ErrBundleTooLarge, clitext.HostFaultMoveBundleTooLarge, nil},
		{sessionmove.ErrTranscriptUnreadable, clitext.HostFaultMoveTranscriptUnreadable, nil},
		{sessionmove.ErrTranscriptTooLarge, clitext.HostFaultMoveTranscriptTooLarge, nil},
		{conversation.ErrInvalidToken, clitext.HostFaultConversationIDRefused, nil},
		{errProjectMissing, clitext.HostFaultProjectMissing, nil},
		{errMaxSessionsInvalid, clitext.HostFaultMaxInvalid, nil},
		{errHostUnreachable, clitext.HostFaultUnreachable, nil},
		{errSetConflict, clitext.HostFaultSetConflict, nil},
		{errSetNothing, clitext.HostFaultSetNothing, nil},
		{errHostKeyFormat, clitext.HostFaultKeyFormat, nil},
		{errProjectsEmpty, clitext.HostFaultProjectsEmpty, nil},
		{errProjectsRequired, clitext.HostFaultProjectsRequired, nil},
		{errProjectName, clitext.HostFaultProjectName, nil},
		{state.ErrUnknownHost, clitext.HostFaultUnknownHost, nil},
		{state.ErrHostExists, clitext.HostFaultHostExists, nil},
		{runner.ErrDigestCommand, clitext.HostFaultDigestCommand, nil},
		{runner.ErrLoadUnreadable, clitext.HostFaultLoadUnread, nil},
		{state.ErrUnknownFullPolicy, clitext.HostFaultWhenFullInvalid, nil},
		{runner.ErrHostKeyUnreadable, clitext.HostFaultKeyUnreadable, nil},
		{runner.ErrBinaryChanged, clitext.HostFaultBinaryChanged, nil},
		{runner.ErrDigestUnreadable, clitext.HostFaultDigestUnread, nil},
		{runner.ErrKnownHostsPath, clitext.HostFaultKnownHostsPath, nil},
		{runner.ErrSSHTooOld, clitext.HostFaultSSHTooOld, nil},
		{runner.ErrSSHVersionUnknown, clitext.HostFaultSSHNoVersion, nil},
		{runner.ErrRSAKeyTooShort, clitext.HostFaultRSAKeyShort, nil},
		{runner.ErrHostKeyTypeUnsupported, clitext.HostFaultHostKeyType, nil},
		{runner.ErrPinnedHostKeyECDSA, clitext.HostFaultPinnedECDSA, nil},
	}
}

func oauthErrorKeys() []hostErrorKey {
	return []hostErrorKey{
		{oauthflow.ErrReconnect, clitext.HostFaultOAuthReconnect, nil},
		{oauthflow.ErrNoTokens, clitext.HostFaultOAuthNoTokens, nil},
		{oauthflow.ErrFlowLate, clitext.HostFaultOAuthLate, nil},
		{oauthflow.ErrProviderRefused, clitext.HostFaultOAuthRefused, nil},
		{oauthflow.ErrProviderUnavailable, clitext.HostFaultOAuthUnavailable, nil},
		{oauthflow.ErrUnnamedRefusal, clitext.HostFaultOAuthUnnamed, nil},
		{oauthflow.ErrNeedsSignIn, clitext.HostFaultOAuthNeedsSignIn, nil},
		{oauthflow.ErrLoopbackBusy, clitext.HostFaultOAuthLoopback, nil},
		{oauthflow.ErrFlowBusy, clitext.HostFaultOAuthBusy, nil},
		{oauthflow.ErrTokensBusy, clitext.HostFaultOAuthTokensBusy, nil},
		{connectors.ErrRemoveAgain, clitext.HostFaultRemoveAgain, nil},
		{connectors.ErrSignInNameBusy, clitext.HostFaultOAuthNameBusy, nil},
		{connectors.ErrClientIDMissing, clitext.HostFaultOAuthClientID, nil},
	}
}

// OAuthSignInKey returns the catalog key of a failure of a browser sign in, and false when err is none of them.
func OAuthSignInKey(err error) (clitext.Key, bool) {
	for _, known := range oauthErrorKeys() {
		if errors.Is(err, known.sentinel) {
			return clitext.Key(known.key), true
		}
	}
	return "", false
}

func localizeHostError(messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, err error) error {
	if err == nil {
		return nil
	}
	resolved := i18n.Resolve(lang)
	if stateText, ok := stateFormatText(cliMessages, resolved, err); ok {
		return localizedHostError{text: stateText, cause: err}
	}
	if personText, ok := approvalPersonText(cliMessages, resolved, err); ok {
		return localizedHostError{text: personText, cause: err}
	}
	if refusedText, ok := authzRefusalText(cliMessages, resolved, err); ok {
		return localizedHostError{text: refusedText, cause: err}
	}
	if moveText, ok := localizedMoveError(messages, cliMessages, resolved, err); ok {
		return localizedHostError{text: moveText, cause: err}
	}
	if clashText, ok := contributedClashText(messages, resolved, err); ok {
		return localizedHostError{text: clashText, cause: err}
	}
	return localizeResolvedHostError(messages, cliMessages, resolved, err)
}

func contributedClashText(messages *hostMessages, lang i18n.Language, err error) (string, bool) {
	clash, found := errors.AsType[*cli.ContributedClashError](err)
	if !found {
		return "", false
	}
	return messages.text(lang, "registry.clash", map[string]any{pathParam: strings.Join(clash.Path, " "), "Existing": strings.Join(clash.Existing, " ")}), true
}

func localizeResolvedHostError(messages *hostMessages, cliMessages *clitext.Messages, resolved i18n.Language, err error) error {
	text := errorTextIn(messages, resolved, err)
	isLocal := isLocalized(err)
	translated := false
	for _, phraseOf := range [...]func(*clitext.Messages, i18n.Language, error) (string, string, bool){symlinkPhrase, tailscaleTimeoutPhrase, tlsHalfConfiguredPhrase, tlsCAFilePhrase, turnIDPhrase} {
		if phrase, original, ok := phraseOf(cliMessages, resolved, err); ok {
			text = strings.Replace(text, original, phrase, 1)
			translated = true
		}
	}
	for _, known := range hostErrorKeysOf(err) {
		if phrase, textErr := cliMessages.Text(resolved, clitext.Key(known.key), known.params); textErr == nil {
			text = strings.Replace(text, known.sentinel.Error(), phrase, 1)
			translated = true
		}
	}
	if !translated && !isLocal {
		return err
	}
	return localizedHostError{text: text, cause: err}
}

func hostErrorKeysOf(err error) []hostErrorKey {
	var matched []hostErrorKey
	for _, table := range [...][]hostErrorKey{hostErrorKeys(), deviceErrorKeys(), oauthErrorKeys()} {
		for _, known := range table {
			if errors.Is(err, known.sentinel) {
				matched = append(matched, known)
			}
		}
	}
	return matched
}

func hostErrorKeyOf(err error) (hostErrorKey, bool) {
	matched := hostErrorKeysOf(err)
	if len(matched) == 0 {
		return hostErrorKey{}, false
	}
	return matched[0], true
}

func symlinkPhrase(cliMessages *clitext.Messages, lang i18n.Language, err error) (string, string, bool) {
	linkErr, found := errors.AsType[*agent.SymlinkedFileError](err)
	if !found {
		return "", "", false
	}
	phrase, textErr := cliMessages.Text(lang, clitext.HostErrMaterializeSymlink, clitext.Params{clitext.ParamPath: linkErr.Path})
	if textErr != nil {
		return "", "", false
	}
	return phrase, linkErr.Error(), true
}

func turnIDPhrase(cliMessages *clitext.Messages, lang i18n.Language, err error) (string, string, bool) {
	turnErr, found := errors.AsType[*TurnIDError](err)
	if !found {
		return "", "", false
	}
	phrase, textErr := cliMessages.Text(lang, turnErr.key, turnErr.params)
	if textErr != nil {
		return "", "", false
	}
	return phrase, turnErr.Error(), true
}

func tlsHalfConfiguredPhrase(cliMessages *clitext.Messages, lang i18n.Language, err error) (string, string, bool) {
	half, found := errors.AsType[*transport.TLSHalfConfiguredError](err)
	if !found {
		return "", "", false
	}
	phrase, textErr := cliMessages.Text(lang, clitext.HostFaultTLSPartial, clitext.Params{clitext.ParamSettings: clitext.Enumeration(half.Missing)})
	if textErr != nil {
		return "", "", false
	}
	return phrase, half.Error(), true
}

func tlsCAFilePhrase(cliMessages *clitext.Messages, lang i18n.Language, err error) (string, string, bool) {
	caErr, found := errors.AsType[*transport.CAFileError](err)
	if !found {
		return "", "", false
	}
	phrase, textErr := cliMessages.Text(lang, clitext.HostFaultTLSCAFile, clitext.Params{clitext.ParamFile: caErr.File})
	if textErr != nil {
		return "", "", false
	}
	return phrase, caErr.Error(), true
}

func tailscaleTimeoutPhrase(cliMessages *clitext.Messages, lang i18n.Language, err error) (string, string, bool) {
	timeout, found := errors.AsType[*tailscale.TimeoutError](err)
	if !found {
		return "", "", false
	}
	phrase, textErr := cliMessages.Text(lang, clitext.DeviceFaultTailscaleTimeout, clitext.Params{clitext.ParamDuration: clitext.FormatDuration(lang, timeout.After)})
	if textErr != nil {
		return "", "", false
	}
	return phrase, tailscale.ErrTimeout.Error(), true
}

func localizeCommandErrors(messages *hostMessages, cliMessages *clitext.Messages, reg *cli.Registry, store *state.State, live *operatorLanguage) {
	reg.Intercept(nil, func(_ contracts.Cmd, next cli.Runner) cli.Runner {
		return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			res, err := next(ctx, input)
			return res, localizeHostError(messages, cliMessages, commandErrorLanguage(store, live.Get(), input), err)
		}
	})
}

func commandErrorLanguage(store *state.State, operator i18n.Language, input contracts.Input) i18n.Language {
	name := input.Get(paramName)
	if name == "" {
		return operator
	}
	return namedSessionLanguage(store, name, operator)
}

func deviceErrorKeys() []hostErrorKey {
	return []hostErrorKey{
		{devices.ErrMalformedDeviceID, clitext.DeviceFaultMalformedID, nil},
		{devices.ErrMalformedCode, clitext.DeviceFaultMalformedCode, nil},
		{devices.ErrUngrantableRole, clitext.DeviceFaultRole, nil},
		{devices.ErrInvalidName, clitext.DeviceFaultName, nil},
		{devices.ErrPairingOpen, clitext.DeviceFaultWindowOpen, nil},
		{devices.ErrNoPairingWindow, clitext.DeviceFaultNoWindow, nil},
		{devices.ErrPairingExpired, clitext.DeviceFaultExpired, nil},
		{devices.ErrPairingAlreadyRedeemed, clitext.DeviceFaultRedeemed, nil},
		{devices.ErrNothingPending, clitext.DeviceFaultNothingPending, nil},
		{devices.ErrWrongCode, clitext.DeviceFaultWrongCode, nil},
		{devices.ErrTooManyAttempts, clitext.DeviceFaultTooMany, nil},
		{devices.ErrBadRequest, clitext.DeviceFaultBadRequest, nil},
		{devices.ErrUnsupportedKey, clitext.DeviceFaultUnsupportedKey, nil},
		{devices.ErrUnknownDevice, clitext.DeviceFaultUnknown, nil},
		{devices.ErrAuthorityFiles, clitext.DeviceFaultAuthority, nil},
		{devices.ErrAuthorityCurve, clitext.HostFaultAuthorityCurve, nil},
		{devices.ErrAuthorityExpired, clitext.DeviceFaultAuthority, nil},
		{devices.ErrUnspecifiedHost, clitext.DeviceFaultUnspecifiedHost, nil},
		{devices.ErrRandomSource, clitext.DeviceFaultRandom, nil},
		{devices.ErrAuthorityMissing, clitext.DeviceFaultAuthorityMissing, nil},
		{devices.ErrRequestTooLarge, clitext.DeviceFaultRequestTooLarge, nil},
		{devices.ErrSigning, clitext.DeviceFaultSigning, nil},
		{devices.ErrFingerprintMismatch, clitext.DeviceFaultFingerprint, nil},
		{devices.ErrMalformedFingerprint, clitext.DeviceFaultMalformedFingerprint, nil},
		{devices.ErrUnsupportedSignature, clitext.DeviceFaultSignature, nil},
		{devices.ErrDeviceRevoked, clitext.DeviceFaultRevoked, nil},
		{devices.ErrDeviceExpired, clitext.DeviceFaultInactive, nil},
		{devices.ErrCertificateExpired, clitext.DeviceFaultCertificateExpired, nil},
		{devices.ErrCertificateMismatch, clitext.DeviceFaultCertificateMismatch, nil},
		{devices.ErrUntrustedCertificate, clitext.DeviceFaultUntrusted, nil},
		{tailscale.ErrUnavailable, clitext.DeviceFaultTailscaleUnavailable, nil},
		{tailscale.ErrNoAddress, clitext.DeviceFaultTailnetAddress, nil},
	}
}
