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
	CmdHelpConnectorPrepare                 = "cli.help.cmd.connector.prepare"
	CmdParamConnectorProposal               = "cli.help.param.connector.proposal"
	CmdParamConnectorPruneSession           = "cli.help.param.connector.prune_session"
	CmdParamConnectorPruneGone              = "cli.help.param.connector.prune_gone"
	CmdParamConnectorInstance               = "cli.help.param.connector.instance"
	CmdParamConnectorAgent                  = "cli.help.param.connector.agent"
	CmdParamConnectorAccess                 = "cli.help.param.connector.access"
	CmdParamConnectorSession                = "cli.help.param.connector.session"
	CmdParamConnectorLimit                  = "cli.help.param.connector.limit"
	CmdParamConnectorEvent                  = "cli.help.param.connector.event"
	CmdParamConnectorLead                   = "cli.help.param.connector.lead"
	CmdParamConnectorPrepareSession         = "cli.help.param.connector.prepare_session"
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
	HostConnectorUsageTree                  = "cli.host.connector.usage_tree"
	HostConnectorUsageTotal                 = "cli.host.connector.usage_total"
	HostConnectorPruned                     = "cli.host.connector.pruned"
	HostConnectorProposed                   = "cli.host.connector.proposed"
	HostConnectorIgnored                    = "cli.host.connector.ignored"
	HostConnectorNoProposals                = "cli.host.connector.no_proposals"
	HostConnectorAgendaPoint                = "cli.host.connector.agenda_point"
	HostConnectorAgendaSpan                 = "cli.host.connector.agenda_span"
	HostConnectorAgendaEmpty                = "cli.host.connector.agenda_empty"
	HostConnectorOriginCalendar             = "cli.host.connector.origin_calendar"
	HostConnectorOriginSchedule             = "cli.host.connector.origin_schedule"
	HostConnectorAgendaSnapshot             = "cli.host.connector.agenda_snapshot"
	HostConnectorAgendaHidden               = "cli.host.connector.agenda_hidden"
	HostConnectorAgendaHiddenAtLeast        = "cli.host.connector.agenda_hidden_at_least"
	HostConnectorFreeSlot                   = "cli.host.connector.free_slot"
	HostConnectorFreeEmpty                  = "cli.host.connector.free_empty"
	HostConnectorPrepared                   = "cli.host.connector.prepared"
	HostConnectorPrepareTask                = "cli.host.connector.prepare_task"
	HostConnectorAlreadyKept                = "cli.host.connector.already_kept"
	HostFaultConnectorProposalMissing       = "cli.host.fault.connector_proposal_missing"
	HostFaultConnectorProposalName          = "cli.host.fault.connector_proposal_name"
	HostFaultConnectorProposalBusy          = "cli.host.fault.connector_proposal_busy"
	HostFaultConnectorSlotTaken             = "cli.host.fault.connector_slot_taken"
	HostFaultConnectorSlotUnchecked         = "cli.host.fault.connector_slot_unchecked"
	HostFaultConnectorWindowReversed        = "cli.host.fault.connector_window_reversed"
	HostFaultConnectorWindowTooLong         = "cli.host.fault.connector_window_too_long"
	HostFaultFreeRead                       = "cli.host.fault.connector_free_read"
	HostFaultMinutesInvalid                 = "cli.host.fault.connector_minutes_invalid"
	HostFaultScheduleCapped                 = "cli.host.fault.connector_schedule_capped"
	HostFaultEventMissing                   = "cli.host.fault.connector_event_missing"
	HostFaultEventNotFound                  = "cli.host.fault.connector_event_not_found"
	HostFaultLeadInvalid                    = "cli.host.fault.connector_lead_invalid"
	HostFaultPrepareSession                 = "cli.host.fault.connector_prepare_session"
	HostFaultPreparePast                    = "cli.host.fault.connector_prepare_past"
	HostFaultConnectorProposalsRead         = "cli.host.fault.connector_proposals_read"
	HostFaultConnectorProposalsWrite        = "cli.host.fault.connector_proposals_write"
	HostFaultConnectorEventsRead            = "cli.host.fault.connector_events_read"
	HostFaultConnectorCreateFromSession     = "cli.host.fault.connector_create_from_session"
	ConnectorUsage                          = "cli.connector.usage"
	ConnectorAdded                          = "cli.connector.added"
	ConnectorSecretMissing                  = "cli.connector.secret_missing"
	ConnectorSettingMissing                 = "cli.connector.setting_missing"
	ConnectorSettingValue                   = "cli.connector.setting_value"
	ConnectorPrompt                         = "cli.connector.prompt"
	HealthConnectorFacts                    = "cli.health.facts.connector"
	HealthConnectorNoTool                   = "cli.health.facts.connector_no_tool"
	HealthConnectorCount                    = "cli.health.facts.connector_count"
	ConnectorOAuthLink                      = "cli.connector.oauth_link"
	ConnectorOAuthNote                      = "cli.connector.oauth_note"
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
	HostFaultLedgerWithoutToken             = "cli.host.fault.ledger_without_token"
	HostFaultLinkUnrecorded                 = "cli.host.fault.link_unrecorded"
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
		CmdHelpConnectorList:                       nil,
		CmdHelpConnectorLog:                        nil,
		CmdHelpConnectorGrant:                      nil,
		CmdHelpConnectorRemove:                     nil,
		CmdHelpConnectorAdd:                        nil,
		CmdHelpConnectorUsage:                      nil,
		CmdHelpConnectorPrune:                      nil,
		CmdHelpConnectorPropose:                    nil,
		CmdHelpConnectorProposals:                  nil,
		CmdHelpConnectorKeep:                       nil,
		CmdHelpConnectorIgnore:                     nil,
		CmdHelpConnectorPrepare:                    nil,
		CmdParamConnectorProposal:                  nil,
		CmdParamConnectorPruneSession:              nil,
		CmdParamConnectorPruneGone:                 nil,
		CmdParamConnectorInstance:                  nil,
		CmdParamConnectorAgent:                     nil,
		CmdParamConnectorAccess:                    nil,
		CmdParamConnectorSession:                   nil,
		CmdParamConnectorLimit:                     nil,
		CmdParamConnectorEvent:                     nil,
		CmdParamConnectorLead:                      nil,
		CmdParamConnectorPrepareSession:            nil,
		CmdParamConnectorNew:                       nil,
		CmdParamConnectorKind:                      nil,
		CmdParamConnectorFolders:                   nil,
		CmdParamConnectorAgents:                    nil,
		HostConnectorNone:                          {ParamFamily},
		HostConnectorNeedsReconnect:                nil,
		HostConnectorTokensUnreadable:              nil,
		HostConnectorCopied:                        {ParamBytes, ParamInstance, ParamPath, ParamTo},
		HostConnectorWrote:                         {ParamBytes, ParamInstance, ParamPath},
		HostConnectorDone:                          {ParamFamily, ParamOperation, ParamInstance},
		HostConnectorGranted:                       {ParamInstance, ParamAgent, ParamAccess},
		HostConnectorRemoved:                       {ParamInstance},
		HostConnectorRemovedUnconfirmed:            {ParamInstance},
		HostConnectorAddRequested:                  {ParamInstance, ParamKind},
		HostConnectorSignedIn:                      {ParamInstance, ParamKind, ParamAccess},
		HostConnectorLogEmpty:                      {ParamFamily},
		HostConnectorLogUnreadable:                 {ParamCount},
		HostConnectorLogSuppressed:                 {ParamCount},
		HostConnectorUsageTree:                     {ParamName, ParamBytes},
		HostConnectorUsageTotal:                    {ParamBytes, ParamLimit},
		HostConnectorPruned:                        {ParamCount, ParamBytes},
		HostConnectorProposed:                      {ParamID, ParamInstance},
		HostConnectorIgnored:                       {ParamID},
		HostConnectorNoProposals:                   {ParamFamily},
		HostConnectorAgendaPoint:                   {ParamStart, ParamTitle, ParamOrigin},
		HostConnectorAgendaSpan:                    {ParamStart, ParamEnd, ParamTitle, ParamOrigin},
		HostConnectorAgendaEmpty:                   nil,
		HostConnectorOriginCalendar:                nil,
		HostConnectorOriginSchedule:                nil,
		HostConnectorAgendaSnapshot:                {ParamStart},
		HostConnectorAgendaHidden:                  {ParamCount},
		HostConnectorAgendaHiddenAtLeast:           {ParamCount},
		HostConnectorFreeSlot:                      {ParamStart, ParamEnd, ParamMinutes},
		HostConnectorFreeEmpty:                     nil,
		HostConnectorPrepared:                      {ParamName, ParamWhen, ParamSession},
		HostConnectorPrepareTask:                   {ParamTitle, ParamStart},
		HostConnectorAlreadyKept:                   {ParamID},
		HostFaultConnectorProposalMissing:          nil,
		HostFaultConnectorProposalName:             nil,
		HostFaultConnectorProposalBusy:             nil,
		HostFaultConnectorSlotTaken:                nil,
		HostFaultConnectorSlotUnchecked:            nil,
		HostFaultConnectorWindowReversed:           nil,
		HostFaultConnectorWindowTooLong:            nil,
		HostFaultFreeRead:                          nil,
		HostFaultMinutesInvalid:                    nil,
		HostFaultScheduleCapped:                    nil,
		HostFaultEventMissing:                      nil,
		HostFaultEventNotFound:                     nil,
		HostFaultLeadInvalid:                       nil,
		HostFaultPrepareSession:                    nil,
		HostFaultPreparePast:                       nil,
		HostFaultConnectorProposalsRead:            nil,
		HostFaultConnectorProposalsWrite:           nil,
		HostFaultConnectorEventsRead:               nil,
		HostFaultConnectorCreateFromSession:        nil,
		ConnectorUsage:                             {ParamFamily, ParamKind, ParamUsage},
		ConnectorAdded:                             {ParamInstance, ParamKind, ParamAccess, ParamFamily},
		ConnectorSecretMissing:                     {ParamName},
		ConnectorOAuthLink:                         {ParamLink},
		ConnectorOAuthNote:                         nil,
		ConnectorOAuthPageSuccess:                  nil,
		ConnectorOAuthPageFailure:                  nil,
		ConnectorSettingMissing:                    {ParamKind, ParamFamily, ParamName},
		ConnectorSettingValue:                      {ParamName},
		ConnectorPrompt:                            {ParamHelp},
		HealthConnectorFacts:                       {ParamVersion, ParamName, ParamCount},
		HealthConnectorNoTool:                      {ParamCommand, ParamName, ParamCount},
		HealthConnectorCount:                       {ParamName, ParamCount},
		"cli.host.fault.connector_name_missing":    nil,
		"cli.host.fault.connector_mixed_forms":     nil,
		"cli.host.fault.connector_prune_target":    nil,
		"cli.host.fault.connector_agent_missing":   nil,
		"cli.host.fault.connector_local_forbidden": nil,
		"cli.host.fault.connector_add_outside":     nil,
		"cli.host.fault.connector_add_parameter":   nil,
		"cli.host.fault.connector_add_kind":        nil,
		"cli.host.fault.connector_add_value":       nil,
		"cli.host.fault.connector_add_folder":      nil,
		"cli.host.fault.connector_sign_in_busy":    nil,
		"cli.host.fault.connector_sign_in_late":    nil,
		"cli.host.fault.connector_sign_in_nowhere": nil,
		HostFaultOAuthReconnect:                    nil,
		HostFaultOAuthNoTokens:                     nil,
		HostFaultOAuthLate:                         nil,
		HostFaultOAuthRefused:                      nil,
		HostFaultOAuthLoopback:                     nil,
		HostFaultOAuthBusy:                         nil,
		HostFaultConnectorForgetStalled:            nil,
		HostFaultConnectorRevocationUnconfirmed:    {ParamInstance},
		HostFaultConnectorSyncBusy:                 nil,
		HostFaultOAuthUnavailable:                  nil,
		HostFaultOAuthNameBusy:                     nil,
		HostFaultOAuthClientID:                     nil,
		HostFaultOAuthUnnamed:                      nil,
		HostFaultOAuthNeedsSignIn:                  nil,
		HostFaultOAuthTokensBusy:                   nil,
		HostFaultRemoveAgain:                       nil,
		HostFaultLedgerWithoutToken:                nil,
		HostFaultLinkUnrecorded:                    nil,
		"cli.host.fault.connector_add_setting":     nil,
	}
}
