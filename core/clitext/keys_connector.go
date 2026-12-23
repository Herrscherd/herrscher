package clitext

// Keys of the verbs every connector family gets, of `herrscher <family> add`
// and of the line of a connector family in health.
const (
	CmdHelpConnectorList                    = "cli.help.cmd.connector.list"
	CmdHelpConnectorLog                     = "cli.help.cmd.connector.log"
	CmdHelpConnectorGrant                   = "cli.help.cmd.connector.grant"
	CmdHelpConnectorRemove                  = "cli.help.cmd.connector.remove"
	CmdHelpConnectorAdd                     = "cli.help.cmd.connector.add"
	CmdHelpConnectorUsage                   = "cli.help.cmd.connector.usage"
	CmdHelpConnectorPrune                   = "cli.help.cmd.connector.prune"
	CmdHelpConnectorPropose                 = "cli.help.cmd.connector.propose"
	CmdHelpConnectorProposals               = "cli.help.cmd.connector.proposals"
	CmdHelpConnectorKeep                    = "cli.help.cmd.connector.keep"
	CmdHelpConnectorIgnore                  = "cli.help.cmd.connector.ignore"
	CmdParamConnectorProposal               = "cli.help.param.connector.proposal"
	CmdParamConnectorPruneSession           = "cli.help.param.connector.prune_session"
	CmdParamConnectorPruneGone              = "cli.help.param.connector.prune_gone"
	CmdParamConnectorInstance               = "cli.help.param.connector.instance"
	CmdParamConnectorAgent                  = "cli.help.param.connector.agent"
	CmdParamConnectorAccess                 = "cli.help.param.connector.access"
	CmdParamConnectorSession                = "cli.help.param.connector.session"
	CmdParamConnectorLimit                  = "cli.help.param.connector.limit"
	CmdParamConnectorNew                    = "cli.help.param.connector.new"
	CmdParamConnectorKind                   = "cli.help.param.connector.kind"
	CmdParamConnectorFolders                = "cli.help.param.connector.folders"
	CmdParamConnectorAgents                 = "cli.help.param.connector.agents"
	HostConnectorNone                       = "cli.host.connector.none"
	HostConnectorNeedsReconnect             = "cli.host.connector.needs_reconnect"
	HostConnectorTokensUnreadable           = "cli.host.connector.tokens_unreadable"
	HostConnectorCopied                     = "cli.host.connector.copied"
	HostConnectorWrote                      = "cli.host.connector.wrote"
	HostConnectorDone                       = "cli.host.connector.done"
	HostConnectorGranted                    = "cli.host.connector.granted"
	HostConnectorRemoved                    = "cli.host.connector.removed"
	HostConnectorRemovedUnconfirmed         = "cli.host.connector.removed_unconfirmed"
	HostConnectorAddRequested               = "cli.host.connector.add_requested"
	HostConnectorSignedIn                   = "cli.host.connector.signed_in"
	HostConnectorLogEmpty                   = "cli.host.connector.log_empty"
	HostConnectorLogUnreadable              = "cli.host.connector.log_unreadable"
	HostConnectorLogSuppressed              = "cli.host.connector.log_suppressed"
	HostConnectorReasonRefused              = "cli.host.connector.reason.refused"
	HostConnectorReasonOperatorOnly         = "cli.host.connector.reason.operator_only"
	HostConnectorReasonOperatorOnlyParam    = "cli.host.connector.reason.operator_only_param"
	HostConnectorReasonJournalFull          = "cli.host.connector.reason.journal_full"
	HostConnectorReasonFailed               = "cli.host.connector.reason.failed"
	HostConnectorReasonCopyNotPlaced        = "cli.host.connector.reason.copy_not_placed"
	HostConnectorReasonPruned               = "cli.host.connector.reason.pruned"
	HostConnectorReasonPathNotUTF8          = "cli.host.connector.reason.path_not_utf8"
	HostConnectorReasonPathControl          = "cli.host.connector.reason.path_control"
	HostConnectorReasonPathInvisible        = "cli.host.connector.reason.path_invisible"
	HostConnectorReasonUnknownOperation     = "cli.host.connector.reason.unknown_operation"
	HostConnectorReasonLocalSymlink         = "cli.host.connector.reason.local_symlink"
	HostConnectorReasonLocalShortName       = "cli.host.connector.reason.local_short_name"
	HostConnectorReasonLocalPathProtected   = "cli.host.connector.reason.local_path_protected"
	HostConnectorReasonLocalPathOutside     = "cli.host.connector.reason.local_path_outside"
	HostConnectorOutcomeDone                = "cli.host.connector.outcome.done"
	HostConnectorOutcomeRefused             = "cli.host.connector.outcome.refused"
	HostConnectorOutcomeFailed              = "cli.host.connector.outcome.failed"
	HostConnectorOutcomeUnsent              = "cli.host.connector.outcome.unsent"
	HostConnectorOutcomeRequested           = "cli.host.connector.outcome.requested"
	HostConnectorOutcomeUnknown             = "cli.host.connector.outcome.unknown"
	HostConnectorUsageTree                  = "cli.host.connector.usage_tree"
	HostConnectorUsageTotal                 = "cli.host.connector.usage_total"
	HostConnectorPruned                     = "cli.host.connector.pruned"
	HostConnectorProposed                   = "cli.host.connector.proposed"
	HostConnectorIgnored                    = "cli.host.connector.ignored"
	HostConnectorNoProposals                = "cli.host.connector.no_proposals"
	HostFaultConnectorNameMissing           = "cli.host.fault.connector_name_missing"
	HostFaultConnectorMixedForms            = "cli.host.fault.connector_mixed_forms"
	HostFaultConnectorPruneTarget           = "cli.host.fault.connector_prune_target"
	HostFaultConnectorAgentMissing          = "cli.host.fault.connector_agent_missing"
	HostFaultConnectorLocalForbidden        = "cli.host.fault.connector_local_forbidden"
	HostFaultConnectorAddOutside            = "cli.host.fault.connector_add_outside"
	HostFaultConnectorAddParameter          = "cli.host.fault.connector_add_parameter"
	HostFaultConnectorAddKind               = "cli.host.fault.connector_add_kind"
	HostFaultConnectorAddValue              = "cli.host.fault.connector_add_value"
	HostFaultConnectorAddFolder             = "cli.host.fault.connector_add_folder"
	HostFaultConnectorSignInBusy            = "cli.host.fault.connector_sign_in_busy"
	HostFaultConnectorSignInLate            = "cli.host.fault.connector_sign_in_late"
	HostFaultConnectorSignInNowhere         = "cli.host.fault.connector_sign_in_nowhere"
	HostFaultConnectorSignInUnconfirmed     = "cli.host.fault.connector_sign_in_unconfirmed"
	HostFaultNoticeWithdrawPending          = "cli.host.fault.notice_withdraw_pending"
	HostFaultConnectorAddSetting            = "cli.host.fault.connector_add_setting"
	HostFaultConnectorProposalMissing       = "cli.host.fault.connector_proposal_missing"
	HostFaultConnectorProposalName          = "cli.host.fault.connector_proposal_name"
	HostFaultConnectorProposalOperation     = "cli.host.fault.connector_proposal_operation"
	HostFaultConnectorProposalBusy          = "cli.host.fault.connector_proposal_busy"
	HostFaultConnectorProposalsRead         = "cli.host.fault.connector_proposals_read"
	HostFaultConnectorProposalsWrite        = "cli.host.fault.connector_proposals_write"
	HostFaultConnectorProposalsFull         = "cli.host.fault.connector_proposals_full"
	HostFaultConnectorCreateFromSession     = "cli.host.fault.connector_create_from_session"
	ConnectorUsage                          = "cli.connector.usage"
	ConnectorAdded                          = "cli.connector.added"
	ConnectorDefaultNotSet                  = "cli.connector.default_not_set"
	ConnectorSecretMissing                  = "cli.connector.secret_missing"
	ConnectorSettingMissing                 = "cli.connector.setting_missing"
	ConnectorSettingValue                   = "cli.connector.setting_value"
	ConnectorPrompt                         = "cli.connector.prompt"
	HealthConnectorFacts                    = "cli.health.facts.connector"
	HealthConnectorNoTool                   = "cli.health.facts.connector_no_tool"
	HealthConnectorCount                    = "cli.health.facts.connector_count"
	ConnectorOAuthLink                      = "cli.connector.oauth_link"
	ConnectorOAuthPageSuccess               = "cli.connector.oauth_page_success"
	ConnectorOAuthPageFailure               = "cli.connector.oauth_page_failure"
	HostFaultOAuthReconnect                 = "cli.host.fault.oauth_reconnect"
	HostFaultOAuthNoTokens                  = "cli.host.fault.oauth_no_tokens"
	HostFaultOAuthLate                      = "cli.host.fault.oauth_late"
	HostFaultOAuthRefused                   = "cli.host.fault.oauth_refused"
	HostFaultOAuthLoopback                  = "cli.host.fault.oauth_loopback"
	HostFaultOAuthBusy                      = "cli.host.fault.oauth_busy"
	HostFaultConnectorForgetStalled         = "cli.host.fault.connector_forget_stalled"
	HostFaultConnectorRevocationUnconfirmed = "cli.host.fault.connector_revocation_unconfirmed"
	HostFaultConnectorSyncBusy              = "cli.host.fault.connector_sync_busy"
	HostFaultOAuthUnavailable               = "cli.host.fault.oauth_unavailable"
	HostFaultOAuthNameBusy                  = "cli.host.fault.oauth_name_busy"
	HostFaultOAuthClientID                  = "cli.host.fault.oauth_client_id"
	HostFaultOAuthUnnamed                   = "cli.host.fault.oauth_unnamed"
	HostFaultOAuthNeedsSignIn               = "cli.host.fault.oauth_needs_sign_in"
	HostFaultOAuthTokensBusy                = "cli.host.fault.oauth_tokens_busy"
	HostFaultRemoveAgain                    = "cli.host.fault.remove_again"
	HostFaultOperatorOnly                   = "cli.host.fault.operator_only"
	HostFaultOperatorOnlyParam              = "cli.host.fault.operator_only_param"
	HostFaultConnectorNoDefaultHost         = "cli.host.fault.connector_no_default_host"
	HostFaultConnectorOutsideFolders        = "cli.host.fault.connector_outside_folders"
	HostFaultConnectorOperatorJournal       = "cli.host.fault.connector_operator_journal"
	HostFaultConnectorLocalProtected        = "cli.host.fault.connector_local_protected"
	HostFaultConnectorLocalShortName        = "cli.host.fault.connector_local_short_name"
	HostFaultConnectorLocalSymlink          = "cli.host.fault.connector_local_symlink"
	HostFaultConnectorNotOAuthKind          = "cli.host.fault.connector_not_oauth_kind"
	HostFaultConnectorGrantTokens           = "cli.host.fault.connector_grant_tokens"
	HostFaultConnectorRepositoryRefused     = "cli.host.fault.connector_repository_refused"
	HostFaultConnectorRepositoryMalformed   = "cli.host.fault.connector_repository_malformed"
	HostFaultConnectorNoWorktree            = "cli.host.fault.connector_no_worktree"
	HostFaultConnectorLocalOutside          = "cli.host.fault.connector_local_outside"
	HostFaultConnectorNoDirectory           = "cli.host.fault.connector_no_directory"
	HostFaultConnectorNotRegularFile        = "cli.host.fault.connector_not_regular_file"
	HostFaultConnectorPathRequired          = "cli.host.fault.connector_path_required"
	HostFaultConnectorUndeclaredSecret      = "cli.host.fault.connector_undeclared_secret"
	HostFaultUnknownEffect                  = "cli.host.fault.unknown_effect"
	HostFaultLedgerWithoutToken             = "cli.host.fault.ledger_without_token"
	HostFaultLinkUnrecorded                 = "cli.host.fault.link_unrecorded"
	HostFaultUnknownPrincipal               = "cli.host.fault.unknown_principal"
	HostFaultNoIncarnation                  = "cli.host.fault.no_incarnation"
	HostFaultJournalUnwritten               = "cli.host.fault.journal_unwritten"
	HostFaultJournalAfterWrite              = "cli.host.fault.journal_after_write"
	HostFaultSessionCloseUnrecorded         = "cli.host.fault.session_close_unrecorded"
	HostFaultSessionCloseInProgress         = "cli.host.fault.session_close_in_progress"
	HostFaultSessionWorkdirGone             = "cli.host.fault.session_workdir_gone"
	HostFaultSessionWatchLocalOnly          = "cli.host.fault.session_watch_local"
	HostFaultPeerAbsent                     = "cli.host.fault.peer_absent"
	HostFaultPeerNotPermitted               = "cli.host.fault.peer_not_permitted"
)

const (
	// ParamInstance is the parameter that carries the name of a connector instance.
	ParamInstance = "Instance"
	// ParamLink is the parameter that carries the authorization link of an OAuth sign in.
	ParamLink = "Link"
	// ParamFamily is the parameter that carries the family of a connector.
	ParamFamily = "Family"
	// ParamOperation is the parameter that carries the name of an operation of a connector.
	ParamOperation = "Operation"
	// ParamHelp is the parameter that carries the rendered help of a setting.
	ParamHelp = "Help"
)

func connectorKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpConnectorList:                    nil,
		CmdHelpConnectorLog:                     nil,
		CmdHelpConnectorGrant:                   {ParamChoices},
		CmdHelpConnectorRemove:                  nil,
		CmdHelpConnectorAdd:                     nil,
		CmdHelpConnectorUsage:                   nil,
		CmdHelpConnectorPrune:                   nil,
		CmdHelpConnectorPropose:                 nil,
		CmdHelpConnectorProposals:               nil,
		CmdHelpConnectorKeep:                    nil,
		CmdHelpConnectorIgnore:                  nil,
		CmdParamConnectorProposal:               nil,
		CmdParamConnectorPruneSession:           nil,
		CmdParamConnectorPruneGone:              nil,
		CmdParamConnectorInstance:               nil,
		CmdParamConnectorAgent:                  nil,
		CmdParamConnectorAccess:                 {ParamChoices},
		CmdParamConnectorSession:                nil,
		CmdParamConnectorLimit:                  nil,
		CmdParamConnectorNew:                    nil,
		CmdParamConnectorKind:                   nil,
		CmdParamConnectorFolders:                nil,
		CmdParamConnectorAgents:                 {ParamChoices},
		HostConnectorNone:                       {ParamFamily},
		HostConnectorNeedsReconnect:             nil,
		HostConnectorTokensUnreadable:           nil,
		HostConnectorCopied:                     {ParamBytes, ParamInstance, ParamPath, ParamTo},
		HostConnectorWrote:                      {ParamBytes, ParamInstance, ParamPath},
		HostConnectorDone:                       {ParamFamily, ParamOperation, ParamInstance},
		HostConnectorGranted:                    {ParamInstance, ParamAgent, ParamAccess},
		HostConnectorRemoved:                    {ParamInstance},
		HostConnectorRemovedUnconfirmed:         {ParamInstance},
		HostConnectorAddRequested:               {ParamInstance, ParamKind},
		HostConnectorSignedIn:                   {ParamInstance, ParamKind, ParamAccess},
		HostConnectorLogEmpty:                   {ParamFamily},
		HostConnectorLogUnreadable:              {ParamCount},
		HostConnectorLogSuppressed:              {ParamCount},
		HostConnectorReasonRefused:              nil,
		HostConnectorReasonOperatorOnly:         nil,
		HostConnectorReasonOperatorOnlyParam:    nil,
		HostConnectorReasonJournalFull:          nil,
		HostConnectorReasonFailed:               nil,
		HostConnectorReasonCopyNotPlaced:        nil,
		HostConnectorReasonPruned:               {ParamCount},
		HostConnectorReasonPathNotUTF8:          nil,
		HostConnectorReasonPathControl:          nil,
		HostConnectorReasonPathInvisible:        nil,
		HostConnectorReasonUnknownOperation:     nil,
		HostConnectorReasonLocalSymlink:         nil,
		HostConnectorReasonLocalShortName:       nil,
		HostConnectorReasonLocalPathProtected:   nil,
		HostConnectorReasonLocalPathOutside:     nil,
		HostConnectorOutcomeDone:                nil,
		HostConnectorOutcomeRefused:             nil,
		HostConnectorOutcomeFailed:              nil,
		HostConnectorOutcomeUnsent:              nil,
		HostConnectorOutcomeRequested:           nil,
		HostConnectorOutcomeUnknown:             nil,
		HostConnectorUsageTree:                  {ParamName, ParamBytes},
		HostConnectorUsageTotal:                 {ParamBytes, ParamLimit},
		HostConnectorPruned:                     {ParamCount, ParamBytes},
		HostConnectorProposed:                   {ParamID, ParamInstance},
		HostConnectorIgnored:                    {ParamID},
		HostConnectorNoProposals:                {ParamFamily},
		HostFaultConnectorProposalMissing:       nil,
		HostFaultConnectorProposalName:          nil,
		HostFaultConnectorProposalOperation:     nil,
		HostFaultConnectorProposalBusy:          nil,
		HostFaultConnectorProposalsRead:         nil,
		HostFaultConnectorProposalsWrite:        nil,
		HostFaultConnectorProposalsFull:         {ParamCount},
		HostFaultConnectorCreateFromSession:     {ParamOperation},
		ConnectorUsage:                          {ParamFamily, ParamKind, ParamUsage},
		ConnectorAdded:                          {ParamInstance, ParamKind, ParamAccess, ParamFamily},
		ConnectorDefaultNotSet:                  {ParamID},
		ConnectorSecretMissing:                  {ParamName},
		ConnectorOAuthLink:                      {ParamLink},
		ConnectorOAuthPageSuccess:               nil,
		ConnectorOAuthPageFailure:               nil,
		ConnectorSettingMissing:                 {ParamKind, ParamFamily, ParamName},
		ConnectorSettingValue:                   {ParamName},
		ConnectorPrompt:                         {ParamHelp},
		HealthConnectorFacts:                    {ParamVersion, ParamName, ParamCount},
		HealthConnectorNoTool:                   {ParamCommand, ParamName, ParamCount},
		HealthConnectorCount:                    {ParamName, ParamCount},
		HostFaultConnectorNameMissing:           nil,
		HostFaultConnectorMixedForms:            nil,
		HostFaultConnectorPruneTarget:           nil,
		HostFaultConnectorAgentMissing:          nil,
		HostFaultConnectorLocalForbidden:        nil,
		HostFaultConnectorAddOutside:            nil,
		HostFaultConnectorAddParameter:          nil,
		HostFaultConnectorAddKind:               nil,
		HostFaultConnectorAddValue:              nil,
		HostFaultConnectorAddFolder:             nil,
		HostFaultConnectorSignInBusy:            nil,
		HostFaultConnectorSignInLate:            nil,
		HostFaultConnectorSignInNowhere:         nil,
		HostFaultConnectorSignInUnconfirmed:     nil,
		HostFaultNoticeWithdrawPending:          nil,
		HostFaultOAuthReconnect:                 nil,
		HostFaultOAuthNoTokens:                  nil,
		HostFaultOAuthLate:                      nil,
		HostFaultOAuthRefused:                   nil,
		HostFaultOAuthLoopback:                  nil,
		HostFaultOAuthBusy:                      nil,
		HostFaultConnectorForgetStalled:         nil,
		HostFaultConnectorRevocationUnconfirmed: {ParamInstance},
		HostFaultConnectorSyncBusy:              nil,
		HostFaultOAuthUnavailable:               nil,
		HostFaultOAuthNameBusy:                  nil,
		HostFaultOAuthClientID:                  nil,
		HostFaultOAuthUnnamed:                   nil,
		HostFaultOAuthNeedsSignIn:               nil,
		HostFaultOAuthTokensBusy:                nil,
		HostFaultRemoveAgain:                    nil,
		HostFaultOperatorOnly:                   nil,
		HostFaultOperatorOnlyParam:              nil,
		HostFaultConnectorNoDefaultHost:         nil,
		HostFaultConnectorOutsideFolders:        nil,
		HostFaultConnectorOperatorJournal:       nil,
		HostFaultConnectorLocalProtected:        nil,
		HostFaultConnectorLocalShortName:        nil,
		HostFaultConnectorLocalSymlink:          nil,
		HostFaultConnectorNotOAuthKind:          nil,
		HostFaultConnectorGrantTokens:           nil,
		HostFaultConnectorRepositoryRefused:     nil,
		HostFaultConnectorRepositoryMalformed:   nil,
		HostFaultConnectorNoWorktree:            nil,
		HostFaultConnectorLocalOutside:          nil,
		HostFaultConnectorNoDirectory:           nil,
		HostFaultConnectorNotRegularFile:        nil,
		HostFaultConnectorPathRequired:          nil,
		HostFaultConnectorUndeclaredSecret:      nil,
		HostFaultUnknownEffect:                  nil,
		HostFaultLedgerWithoutToken:             nil,
		HostFaultLinkUnrecorded:                 nil,
		HostFaultUnknownPrincipal:               nil,
		HostFaultNoIncarnation:                  nil,
		HostFaultJournalUnwritten:               nil,
		HostFaultJournalAfterWrite:              nil,
		HostFaultSessionCloseUnrecorded:         nil,
		HostFaultSessionCloseInProgress:         nil,
		HostFaultSessionWorkdirGone:             nil,
		HostFaultSessionWatchLocalOnly:          nil,
		HostFaultPeerAbsent:                     nil,
		HostFaultPeerNotPermitted:               nil,
		HostFaultConnectorAddSetting:            nil,
	}
}
