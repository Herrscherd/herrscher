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
}

func hostErrorKeys() []hostErrorKey {
	return []hostErrorKey{
		{errLedgerEntryWithoutToken, clitext.HostFaultLedgerWithoutToken},
		{contracts.ErrPeerAbsent, clitext.HostFaultPeerAbsent},
		{contracts.ErrPeerNotPermitted, clitext.HostFaultPeerNotPermitted},
		{errConnectorProposalName, clitext.HostFaultConnectorProposalName},
		{errConnectorProposalMissing, clitext.HostFaultConnectorProposalMissing},
		{errConnectorProposalOperation, clitext.HostFaultConnectorProposalOperation},
		{errConnectorProposalsRead, clitext.HostFaultConnectorProposalsRead},
		{errConnectorProposalsWrite, clitext.HostFaultConnectorProposalsWrite},
		{errConnectorProposalBusy, clitext.HostFaultConnectorProposalBusy},
		{errLinkUnrecorded, clitext.HostFaultLinkUnrecorded},
		{errSessionCloseUnrecorded, clitext.HostFaultSessionCloseUnrecorded},
		{errSessionCloseInProgress, clitext.HostFaultSessionCloseInProgress},
		{errSessionWorkdirGone, clitext.HostFaultSessionWorkdirGone},
		{errSessionWatchLocalOnly, clitext.HostFaultSessionWatchLocalOnly},
		{errSessionGitRemote, clitext.HostFaultSessionGitRemote},
		{errSessionGitNoDir, clitext.HostFaultSessionGitNoDir},
		{errSessionGitDetached, clitext.HostFaultSessionGitDetached},
		{errSessionGitRead, clitext.HostFaultSessionGitRead},
		{errGitLogShape, clitext.HostFaultGitLogShape},
		{errConnectionTokenVendor, clitext.HostFaultConnectionAuthVendor},
		{errConnectionTokenEmpty, clitext.HostFaultConnectionBlankInput},
		{errConnectionLimit, clitext.HostFaultConnectionLimit},
		{errConnectionLimitMaximum, clitext.HostFaultConnectionLimitMaximum},
		{connectors.ErrUnknownPrincipal, clitext.HostFaultUnknownPrincipal},
		{connectors.ErrNoIncarnation, clitext.HostFaultNoIncarnation},
		{ErrSignInConnectorMissing, clitext.HostFaultSignInConnectorMissing},
		{errSignInKindMissing, clitext.HostFaultSignInKindMissing},
		{errMCPSessionName, clitext.MCPErrSessionName},
		{config.ErrKeysVaultName, "cli.host.fault.keys_vault_name"},
		{keyproxy.ErrKeyVault, "cli.host.fault.key_vault"},
		{vault.ErrUnknownVersion, "cli.host.fault.vault_unknown_version"},
		{vault.ErrKeyAbsent, "cli.host.fault.vault_key_absent"},
		{vault.ErrKeyringTimeout, "cli.host.fault.vault_keyring_timeout"},
		{vault.ErrKeyFileOpen, "cli.host.fault.vault_key_file_open"},
		{vault.ErrKeyNotRegular, "cli.host.fault.vault_key_not_regular"},
		{vault.ErrKeyLength, "cli.host.fault.vault_key_length"},
		{vault.ErrKeyEncoding, "cli.host.fault.vault_key_encoding"},
		{vault.ErrLocked, "cli.host.fault.vault_locked"},
		{vault.ErrEmptySecret, "cli.host.fault.vault_empty_secret"},
		{vault.ErrNotFound, "cli.host.fault.vault_not_found"},
		{vault.ErrBadName, "cli.host.fault.vault_bad_name"},
		{vault.ErrNothingToRotate, "cli.host.fault.vault_nothing_to_rotate"},
		{vault.ErrWriteInProgress, "cli.host.fault.vault_write_in_progress"},
		{vault.ErrNotPostQuantum, "cli.host.fault.vault_not_post_quantum"},
		{vault.ErrBadRecipient, "cli.host.fault.vault_bad_recipient"},
		{vault.ErrExportTooLarge, "cli.host.fault.vault_export_too_large"},
		{vault.ErrExportWrite, "cli.host.fault.vault_export_write"},
		{vault.ErrExportExists, "cli.host.fault.vault_export_exists"},
		{errConversationAccount, "cli.host.fault.conversation_account"},
		{errConversationFork, "cli.host.fault.conversation_fork"},
		{errConversationRestore, "cli.host.fault.conversation_restore"},
		{errScopeConflict, "cli.host.fault.scope_conflict"},
		{errNoRiskModel, "cli.host.fault.no_risk_model"},
		{errAnnounceDisabled, "cli.host.fault.announce_disabled"},
		{errAnnounceNoDirect, "cli.host.fault.announce_no_direct"},
		{errAnnounceNoAddress, "cli.host.fault.announce_no_address"},
		{errAnnounceStart, "cli.host.fault.announce_start"},
		{ErrNATSNeedsTLSURL, "cli.host.fault.nats_needs_tls_url"},
		{ErrNATSURLNamesNoServer, "cli.host.fault.nats_url_names_no_server"},
		{errAnnounceStopped, "cli.host.fault.announce_stopped"},
		{errRiskUnreadable, "cli.host.fault.risk_unreadable"},
		{errWhatInvalid, "cli.host.fault.what_invalid"},
		{errRewindNeedsDaemon, "cli.host.fault.rewind_needs_daemon"},
		{errForkNeedsDaemon, "cli.host.fault.fork_needs_daemon"},
		{errTurnInFlight, "cli.host.fault.turn_in_flight"},
		{errCheckpointNumber, "cli.host.fault.checkpoint_number"},
		{errNotCheckpointable, "cli.host.fault.not_checkpointable"},
		{errForkNoWorktree, "cli.host.fault.fork_no_worktree"},
		{errCompactUnsupported, "cli.host.fault.compact_unsupported"},
		{errBridgeGone, "cli.host.fault.bridge_gone"},
		{errHistoryTimeout, "cli.host.fault.history_timeout"},
		{errCompactionTimeout, "cli.host.fault.compaction_timeout"},
		{errTurnQueueFull, "cli.host.fault.turn_queue_full"},
		{errTurnQueueFullAfterSend, "cli.host.fault.turn_queue_full_after_send"},
		{errDemuxStopped, "cli.host.fault.demux_stopped"},
		{errContextBusy, "cli.host.fault.context_busy"},
		{errTooManyEdits, "cli.host.fault.too_many_edits"},
		{errTailnetPort, "cli.host.fault.tailnet_port"},
		{errHealthNotReady, "cli.host.fault.health_not_ready"},
		{errNoCompactorFactory, "cli.host.fault.no_compactor_factory"},
		{errNilCompactor, "cli.host.fault.nil_compactor"},
		{errNoCompactorPlugin, "cli.host.fault.no_compactor_plugin"},
		{errCompactQueueFull, "cli.host.fault.compact_queue_full"},
		{errWarningAbandoned, "cli.host.fault.warning_abandoned"},
		{errWarningLate, "cli.host.fault.warning_late"},
		{errRequestNameMissing, "cli.host.fault.request_name_missing"},
		{errApproveRuleUsesRules, "cli.host.fault.approve_rule_uses_rules"},
		{errApproveAskUnauthenticated, "cli.host.fault.approve_ask_unauthenticated"},
		{errMCPHeaderUnauthenticated, "cli.host.fault.mcp_header_unauthenticated"},
		{errMCPHeaderNotYours, "cli.host.fault.mcp_header_not_yours"},
		{errMCPHeaderUnavailable, "cli.host.fault.mcp_header_unavailable"},
		{errMCPHeaderNoDaemon, "cli.host.fault.mcp_header_no_daemon"},
		{errSeedWithoutApprovalDesk, "cli.host.fault.seed_without_approval_desk"},
		{errMemoryLocateUnsupported, "cli.host.fault.memory_locate_unsupported"},
		{errMemoryForgetUnsupported, "cli.host.fault.memory_forget_unsupported"},
		{errCommandSocketEmpty, "cli.host.fault.command_socket_empty"},
		{errProtocolMismatch, "cli.host.fault.protocol_mismatch"},
		{errEventProtocolMismatch, "cli.host.fault.event_protocol_mismatch"},
		{errDaemonRequired, "cli.host.fault.daemon_required"},
		{ErrStateLockBusy, "cli.host.fault.state_lock_busy"},
		{errNoGatewayPlugin, "cli.host.fault.no_gateway_plugin"},
		{errGatewayFactoryEmpty, "cli.host.fault.gateway_factory_empty"},
		{errHostNameMissing, "cli.host.fault.host_name_missing"},
		{errLocalHostReserved, "cli.host.fault.local_host_reserved"},
		{errNoMemoryPlugin, "cli.host.fault.no_memory_plugin"},
		{errPrincipalMissing, "cli.host.fault.principal_missing"},
		{errPrincipalExample, "cli.host.fault.principal_example"},
		{errLocalPrincipalRole, "cli.host.fault.local_principal_role"},
		{errUIProfileTooLarge, "cli.host.fault.ui_profile_too_large"},
		{errUIProfileNotJSON, "cli.host.fault.ui_profile_not_json"},
		{errUIProfileNoPerson, "cli.host.fault.ui_profile_no_person"},
		{errUIProfileRevisionStale, "cli.host.fault.ui_profile_revision_stale"},
		{errUICatalog, "cli.host.fault.ui_catalog"},
		{errUIAppTooLarge, "cli.host.fault.ui_app_too_large"},
		{errUIAppNotJSON, "cli.host.fault.ui_app_not_json"},
		{errUIAppID, "cli.host.fault.ui_app_id"},
		{errUIAppInvalid, "cli.host.fault.ui_app_invalid"},
		{errUIAppCollides, "cli.host.fault.ui_app_collides"},
		{errUIAppLimit, "cli.host.fault.ui_app_limit"},
		{errUIAppExists, "cli.host.fault.ui_app_exists"},
		{errUIAppMissing, "cli.host.fault.ui_app_missing"},
		{errUIAppRevisionStale, "cli.host.fault.ui_app_revision_stale"},
		{errUIAppNoPerson, "cli.host.fault.ui_app_no_person"},
		{errSourceNotSet, "cli.host.fault.source_not_set"},
		{errWorktreeSubcommand, "cli.host.fault.worktree_subcommand"},
		{errWorktreeMaterializeRequired, "cli.host.fault.worktree_materialize_required"},
		{errWorktreeSessionsRead, "cli.host.fault.worktree_sessions_read"},
		{errSeedTimeout, "cli.host.fault.seed_timeout"},
		{errSeedArchivedSession, "cli.host.fault.seed_archived_session"},
		{errNoBackendPlugin, "cli.host.fault.no_backend_plugin"},
		{errDefaultBackendUnset, "cli.host.fault.default_backend_unset"},
		{errHostNoneRegistered, "cli.host.fault.host_none_registered"},
		{errConnectorNameMissing, "cli.host.fault.connector_name_missing"},
		{errConnectorMixedForms, "cli.host.fault.connector_mixed_forms"},
		{errConnectorPruneTarget, "cli.host.fault.connector_prune_target"},
		{errConnectorAgentMissing, "cli.host.fault.connector_agent_missing"},
		{errConnectorLocalForbidden, "cli.host.fault.connector_local_forbidden"},
		{errConnectorAddOutside, "cli.host.fault.connector_add_outside"},
		{errConnectorAddParameter, "cli.host.fault.connector_add_parameter"},
		{errConnectorAddKind, "cli.host.fault.connector_add_kind"},
		{errConnectorAddValue, "cli.host.fault.connector_add_value"},
		{errConnectorAddFolder, "cli.host.fault.connector_add_folder"},
		{errConnectorSignInBusy, "cli.host.fault.connector_sign_in_busy"},
		{errConnectorSignInLate, "cli.host.fault.connector_sign_in_late"},
		{errConnectorSignInNowhere, "cli.host.fault.connector_sign_in_nowhere"},
		{errLinkUnconfirmed, "cli.host.fault.connector_sign_in_unconfirmed"},
		{errNoticeWithdrawPending, "cli.host.fault.notice_withdraw_pending"},
		{errConnectorAddSetting, "cli.host.fault.connector_add_setting"},
		{errGatewayOnlyNoModel, "cli.host.fault.gateway_only_no_model"},
		{errFanoutNoTasks, "cli.host.fault.fanout_no_tasks"},
		{errRouteEmptyTask, "cli.host.fault.route_empty_task"},
		{errRouteNoAgent, "cli.host.fault.route_no_agent"},
		{errSealExpectedPositive, "cli.host.fault.seal_expected_positive"},
		{errDiscoveryNoAnswer, "cli.host.fault.discovery_no_answer"},
		{errCacheLockBusy, "cli.host.fault.cache_lock_busy"},
		{filelock.ErrNotOwned, "cli.host.fault.lock_not_owned"},
		{filelock.ErrSymlink, "cli.host.fault.lock_symlink"},
		{filelock.ErrUnsupportedPlatform, "cli.host.fault.lock_unsupported_platform"},
		{errNoPendingChoice, "cli.host.fault.no_pending_choice"},
		{errHandoffTargets, "cli.host.fault.handoff_targets"},
		{errHandoffAgentTargets, "cli.host.fault.handoff_agent_targets"},
		{errHandoffAgentHost, "cli.host.fault.handoff_agent_host"},
		{errHandoffNoCreate, "cli.host.fault.handoff_no_create"},
		{errHandoffNoSource, "cli.host.fault.handoff_no_source"},
		{errHandoffBusy, "cli.host.fault.handoff_busy"},
		{errHandoffQuota, "cli.host.fault.handoff_quota"},
		{errShellRefused, "cli.host.fault.shell_refused"},
		{errDaemonEventsUnreachable, "cli.host.fault.daemon_events_unreachable"},
		{errDaemonInstanceUnrecorded, "cli.host.fault.daemon_instance_unrecorded"},
		{errProxyDaemonAbsent, "cli.host.fault.proxy_daemon_absent"},
		{errProxyDialFailed, "cli.host.fault.proxy_dial_failed"},
		{errProxyUnsupportedPlatform, "cli.host.fault.proxy_unsupported_platform"},
		{errProxyNoHalfClose, "cli.host.fault.proxy_no_half_close"},
		{errUnknownProxyChannel, "cli.host.fault.proxy_unknown_channel"},
		{errSocketTaken, "cli.host.fault.socket_taken"},
		{errInstanceLocked, "cli.host.fault.instance_locked"},
		{errNoRuntimeLayout, "cli.host.fault.no_runtime_dir"},
		{errIssueWebhookStopped, "cli.host.fault.issue_webhook_stopped"},
		{errWebhookUndeclared, "cli.host.fault.issue_webhook_undeclared"},
		{errOrphanClaimRelease, "cli.host.fault.orphan_claim_release"},
		{errHubClosed, "cli.host.fault.hub_closed"},
		{errSeedTimedOut, "cli.host.fault.seed_timed_out"},
		{supervisor.ErrStillStopping, "cli.host.fault.still_stopping"},
		{errEmptyShellCommand, "cli.host.fault.empty_shell_command"},
		{errUnknownShellSession, "cli.host.fault.unknown_shell_session"},
		{errRemoteShellSession, "cli.host.fault.remote_shell_session"},
		{errUnsupportedLang, "cli.host.fault.unsupported_lang"},
		{usage.ErrEmptyValue, "cli.host.fault.usage_empty_value"},
		{errDeviceIDMissing, clitext.HostDeviceIDMissing},
		{errDeviceCodeMissing, clitext.HostDeviceCodeMissing},
		{errDeviceNeedsRoles, clitext.DeviceFaultNeedsRoles},
		{errScopedAnswerRole, clitext.FaultScopedAnswerRole},
		{errHumanAnswerRole, clitext.FaultHumanAnswerRole},
		{errRoleNeedsLocal, clitext.FaultRoleNeedsLocal},
		{errVerbUndeclared, clitext.FaultVerbUndeclared},
		{errIdentityUnlinked, clitext.HostFaultIdentityUnlinked},
		{errPersonNeedsOperator, clitext.HostFaultPersonOperator},
		{errConnectionNoToken, clitext.HostFaultConnectionNoAuth},
		{errTokenExhausted, clitext.HostFaultAuthExhausted},
		{errTokenRefused, clitext.HostFaultAuthRefused},
		{errConnectionNeedsOperator, clitext.HostFaultConnectionOperator},
		{connectors.ErrUnknownEffect, clitext.HostFaultUnknownEffect},
		{errConnectionRefMissing, clitext.HostFaultConnectionRefMissing},
		{errOrgOperand, clitext.HostFaultOrgOperand},
		{errOrgRoleWord, clitext.HostFaultOrgRoleWord},
		{errOrgTargetWrong, clitext.HostFaultOrgTargetWrong},
		{errOrgMemberOperand, clitext.HostFaultOrgMemberOperand},
		{errConnectionMoveRight, clitext.HostFaultConnectionMove},
		{errConnectionManaged, clitext.HostFaultConnectionManaged},
		{errConnectionType, clitext.HostFaultConnectionType},
		{errConnectionRight, clitext.HostFaultConnectionRight},
		{errConnectionLogRight, clitext.HostFaultConnectionLogRight},
		{errConnectionLogNone, clitext.HostConnectionLogNone},
		{errConnectionNotShared, clitext.HostFaultConnectionNotShared},
		{state.ErrConnectionNotMember, clitext.HostFaultConnectionNotMember},
		{errAccessAsked, clitext.HostFaultAccessAsked},
		{errAccessSessionScope, clitext.HostFaultAccessSession},
		{errConnectionRequestLevel, clitext.HostFaultConnectionRequestLevel},
		{errAccessDenied, clitext.HostFaultAccessDenied},
		{errAccessNotOwner, clitext.HostFaultAccessNotOwner},
		{errConnectionRawTokenLevel, clitext.HostFaultConnectionRawLevel},
		{errConnectionShareTarget, clitext.HostFaultConnectionShareTarget},
		{errConnectionShareLevel, clitext.HostFaultConnectionShareLevel},
		{state.ErrShareKindUnsupported, clitext.HostFaultConnectionShareKind},
		{state.ErrShareUnknown, clitext.HostFaultConnectionShareUnknown},
		{state.ErrShareTargetUnknown, clitext.HostFaultConnectionShareTargetUnknown},
		{errPersonIDMissing, clitext.HostFaultPersonIDMissing},
		{errPersonIDInvalid, clitext.HostFaultPersonIDInvalid},
		{errPersonIdentityBad, clitext.HostFaultPersonIdentityBad},
		{errEnvKey, "cli.host.fault.env_key"},
		{errEnvValue, "cli.host.fault.env_value"},
		{errEnvValueTooLong, "cli.host.fault.env_value_too_long"},
		{errEnvNoFile, "cli.host.fault.env_no_file"},
		{errEnvNoSuchKey, "cli.host.fault.env_no_such_key"},
		{errEnvNoSuchSecret, "cli.host.fault.env_no_such_secret"},
		{errSecretSession, "cli.host.fault.secret_from_session"},
		{errSettingsNoPlugin, "cli.host.fault.settings_no_plugin"},
		{errSettingUndeclared, "cli.host.fault.settings_undeclared"},
		{errSettingNoEnv, "cli.host.fault.settings_no_env"},
		{errSettingNoValue, "cli.host.fault.settings_no_value"},
		{errSettingSession, "cli.host.fault.settings_session"},
		{errSettingSecretName, "cli.host.fault.setting_secret_name"},
		{errSettingRequired, "cli.host.fault.setting_required"},
		{errSettingURL, "cli.host.fault.setting_url"},
		{errSettingNumber, "cli.host.fault.setting_number"},
		{errSettingDuration, "cli.host.fault.setting_duration"},
		{errSettingBool, "cli.host.fault.setting_bool"},
		{errSettingChoice, "cli.host.fault.setting_choice"},
		{errSessionOriginForged, "cli.host.fault.session_origin_forged"},
		{errEnvRequestOutside, "cli.host.fault.env_request_outside"},
		{errEnvRequestUnheard, "cli.host.fault.env_request_unheard"},
		{errEnvQuote, "cli.host.fault.env_quote"},
		{errSelfToolsSilent, "cli.host.fault.self_tools_silent"},
		{errAccessRefusalTextUnavailable, "cli.host.fault.access_refusal_text_unavailable"},
		{errHostKeyMismatch, clitext.HostFaultKeyMismatch},
		{errHostKeyChanged, clitext.HostFaultKeyChanged},
		{errHostKeyPinMissing, clitext.HostFaultKeyPinMissing},
		{errHostFull, clitext.HostFaultHostFull},
		{errHostWaitLimit, clitext.HostFaultWaitLimit},
		{errProjectNotAllowed, clitext.HostFaultProjectDenied},
		{errProjectRoleTooLow, clitext.HostFaultProjectRole},
		{errProjectHostDenied, clitext.HostFaultProjectHost},
		{state.ErrCallerUnlinked, clitext.HostFaultCallerUnlinked},
		{errMoveNoName, clitext.HostFaultMoveNoName},
		{errMoveNoHost, clitext.HostFaultMoveNoHost},
		{errMoveSameHost, clitext.HostFaultMoveSameHost},
		{errMoveBusy, clitext.HostFaultMoveBusy},
		{errMovePending, clitext.HostFaultMovePending},
		{errMoveStopping, clitext.HostFaultMoveStopping},
		{errMoveScratch, clitext.HostFaultMoveScratch},
		{errMoveRunDir, clitext.HostFaultMoveRunDir},
		{errMoveNotGit, clitext.HostFaultMoveNotGit},
		{errMoveForeignPath, clitext.HostFaultMoveForeignPath},
		{errMoveManifest, clitext.HostFaultMoveManifest},
		{errMoveFailed, clitext.HostFaultMoveFailed},
		{errMoveHandoffRefused, clitext.HostFaultMoveHandoffRefused},
		{sessionmove.ErrNotWorktree, clitext.HostFaultMoveNotWorktree},
		{sessionmove.ErrDigestMismatch, clitext.HostFaultMoveDigestMismatch},
		{sessionmove.ErrBundleInvalid, clitext.HostFaultMoveBundleInvalid},
		{sessionmove.ErrHeadMismatch, clitext.HostFaultMoveHeadMismatch},
		{sessionmove.ErrBundleTooLarge, clitext.HostFaultMoveBundleTooLarge},
		{sessionmove.ErrTranscriptUnreadable, clitext.HostFaultMoveTranscriptUnreadable},
		{sessionmove.ErrTranscriptTooLarge, clitext.HostFaultMoveTranscriptTooLarge},
		{conversation.ErrInvalidToken, clitext.HostFaultConversationIDRefused},
		{errProjectMissing, clitext.HostFaultProjectMissing},
		{errMaxSessionsInvalid, clitext.HostFaultMaxInvalid},
		{errHostUnreachable, clitext.HostFaultUnreachable},
		{errSetConflict, clitext.HostFaultSetConflict},
		{errSetNothing, clitext.HostFaultSetNothing},
		{errHostKeyFormat, clitext.HostFaultKeyFormat},
		{errProjectsEmpty, clitext.HostFaultProjectsEmpty},
		{errProjectsRequired, clitext.HostFaultProjectsRequired},
		{errProjectName, clitext.HostFaultProjectName},
		{state.ErrUnknownHost, clitext.HostFaultUnknownHost},
		{state.ErrHostExists, clitext.HostFaultHostExists},
		{runner.ErrDigestCommand, clitext.HostFaultDigestCommand},
		{runner.ErrLoadUnreadable, clitext.HostFaultLoadUnread},
		{state.ErrUnknownFullPolicy, clitext.HostFaultWhenFullInvalid},
		{runner.ErrHostKeyUnreadable, clitext.HostFaultKeyUnreadable},
		{runner.ErrBinaryChanged, clitext.HostFaultBinaryChanged},
		{runner.ErrDigestUnreadable, clitext.HostFaultDigestUnread},
		{runner.ErrKnownHostsPath, clitext.HostFaultKnownHostsPath},
		{runner.ErrSSHTooOld, clitext.HostFaultSSHTooOld},
		{runner.ErrSSHVersionUnknown, clitext.HostFaultSSHNoVersion},
		{runner.ErrRSAKeyTooShort, clitext.HostFaultRSAKeyShort},
		{runner.ErrHostKeyTypeUnsupported, clitext.HostFaultHostKeyType},
		{runner.ErrPinnedHostKeyECDSA, clitext.HostFaultPinnedECDSA},
	}
}

func oauthErrorKeys() []hostErrorKey {
	return []hostErrorKey{
		{oauthflow.ErrReconnect, clitext.HostFaultOAuthReconnect},
		{oauthflow.ErrNoTokens, clitext.HostFaultOAuthNoTokens},
		{oauthflow.ErrFlowLate, clitext.HostFaultOAuthLate},
		{oauthflow.ErrProviderRefused, clitext.HostFaultOAuthRefused},
		{oauthflow.ErrProviderUnavailable, clitext.HostFaultOAuthUnavailable},
		{oauthflow.ErrUnnamedRefusal, clitext.HostFaultOAuthUnnamed},
		{oauthflow.ErrNeedsSignIn, clitext.HostFaultOAuthNeedsSignIn},
		{oauthflow.ErrLoopbackBusy, clitext.HostFaultOAuthLoopback},
		{oauthflow.ErrFlowBusy, clitext.HostFaultOAuthBusy},
		{oauthflow.ErrTokensBusy, clitext.HostFaultOAuthTokensBusy},
		{connectors.ErrRemoveAgain, clitext.HostFaultRemoveAgain},
		{connectors.ErrSignInNameBusy, clitext.HostFaultOAuthNameBusy},
		{connectors.ErrClientIDMissing, clitext.HostFaultOAuthClientID},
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
	for _, table := range [...][]hostErrorKey{hostErrorKeys(), deviceErrorKeys(), oauthErrorKeys()} {
		for _, known := range table {
			if !errors.Is(err, known.sentinel) {
				continue
			}
			phrase, textErr := cliMessages.Text(resolved, clitext.Key(known.key), nil)
			if textErr != nil {
				continue
			}
			text = strings.Replace(text, known.sentinel.Error(), phrase, 1)
			translated = true
		}
	}
	if !translated && !isLocal {
		return err
	}
	return localizedHostError{text: text, cause: err}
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
	phrase, textErr := cliMessages.Text(lang, clitext.HostFaultTLSPartial, clitext.Params{clitext.ParamSettings: strings.Join(half.Missing, ", ")})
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
		{devices.ErrMalformedDeviceID, clitext.DeviceFaultMalformedID},
		{devices.ErrMalformedCode, clitext.DeviceFaultMalformedCode},
		{devices.ErrUngrantableRole, clitext.DeviceFaultRole},
		{devices.ErrInvalidName, clitext.DeviceFaultName},
		{devices.ErrPairingOpen, clitext.DeviceFaultWindowOpen},
		{devices.ErrNoPairingWindow, clitext.DeviceFaultNoWindow},
		{devices.ErrPairingExpired, clitext.DeviceFaultExpired},
		{devices.ErrPairingAlreadyRedeemed, clitext.DeviceFaultRedeemed},
		{devices.ErrNothingPending, clitext.DeviceFaultNothingPending},
		{devices.ErrWrongCode, clitext.DeviceFaultWrongCode},
		{devices.ErrTooManyAttempts, clitext.DeviceFaultTooMany},
		{devices.ErrBadRequest, clitext.DeviceFaultBadRequest},
		{devices.ErrUnsupportedKey, clitext.DeviceFaultUnsupportedKey},
		{devices.ErrUnknownDevice, clitext.DeviceFaultUnknown},
		{devices.ErrAuthorityFiles, clitext.DeviceFaultAuthority},
		{devices.ErrAuthorityCurve, clitext.HostFaultAuthorityCurve},
		{devices.ErrAuthorityExpired, clitext.DeviceFaultAuthority},
		{devices.ErrUnspecifiedHost, clitext.DeviceFaultUnspecifiedHost},
		{devices.ErrRandomSource, clitext.DeviceFaultRandom},
		{devices.ErrAuthorityMissing, clitext.DeviceFaultAuthorityMissing},
		{devices.ErrRequestTooLarge, clitext.DeviceFaultRequestTooLarge},
		{devices.ErrSigning, clitext.DeviceFaultSigning},
		{devices.ErrFingerprintMismatch, clitext.DeviceFaultFingerprint},
		{devices.ErrMalformedFingerprint, clitext.DeviceFaultMalformedFingerprint},
		{devices.ErrUnsupportedSignature, clitext.DeviceFaultSignature},
		{devices.ErrDeviceRevoked, clitext.DeviceFaultRevoked},
		{devices.ErrDeviceExpired, clitext.DeviceFaultInactive},
		{devices.ErrCertificateExpired, clitext.DeviceFaultCertificateExpired},
		{devices.ErrCertificateMismatch, clitext.DeviceFaultCertificateMismatch},
		{devices.ErrUntrustedCertificate, clitext.DeviceFaultUntrusted},
		{tailscale.ErrUnavailable, clitext.DeviceFaultTailscaleUnavailable},
		{tailscale.ErrNoAddress, clitext.DeviceFaultTailnetAddress},
	}
}
