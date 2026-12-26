package clitext

// Message keys of host key pinning, session limits and host load replies.
const (
	HostKeyPresented              = "cli.host.key.presented"
	HostKeyTrusted                = "cli.host.key.trusted"
	HostKeyChangedNotice          = "cli.host.key.changed"
	HostKeyStatePinned            = "cli.host.key.state_pinned"
	HostKeyStateBlocked           = "cli.host.key.state_blocked"
	HostSessionsLine              = "cli.host.sessions.line"
	HostSessionsUnlimited         = "cli.host.sessions.unlimited"
	HostLoadLine                  = "cli.host.load.line"
	HostLoadUnknown               = "cli.host.load.unknown"
	HostResourcesLine             = "cli.host.resources.line"
	HostResourcesUnknown          = "cli.host.resources.unknown"
	HostResourcesUnreadable       = "cli.host.resources.unreadable"
	HostCheckNoProvision          = "cli.host.check.no_provision"
	HostCheckUnanswered           = "cli.host.check.unanswered"
	HostAccountsUnreadable        = "cli.host.accounts.unreadable"
	HostAccountsNoHost            = "cli.host.accounts.no_host"
	HostCheckDrift                = "cli.host.check.drift"
	HostCheckNoWorkspace          = "cli.host.check.no_workspace"
	HostCheckWorkspaceMissing     = "cli.host.check.workspace_missing"
	HostCheckGitMissing           = "cli.host.check.git_missing"
	HostCheckWorkspaceTimeout     = "cli.host.check.workspace_timed_out"
	HostCheckGitTimeout           = "cli.host.check.git_timed_out"
	HostListDetail                = "cli.host.list.detail"
	HostSetDone                   = "cli.host.set.done"
	HostWarnMCPPending            = "cli.host.warn.mcp_pending"
	HostWarnRefusedConnector      = "cli.host.warn.refused_connector"
	HostWarnConnectorWord         = "cli.host.warn.connector_word"
	HostWarnConnectorReserved     = "cli.host.warn.connector_reserved"
	HostWarnConnectorTaken        = "cli.host.warn.connector_taken"
	HostWarnConnectorFile         = "cli.host.warn.connector_file"
	HostWarnConnectorDir          = "cli.host.warn.connector_dir"
	HostWarnConnectorDeclared     = "cli.host.warn.connector_declared"
	HostFaultKeyMismatch          = "cli.host.fault.key_mismatch"
	HostFaultKeyChanged           = "cli.host.fault.key_changed"
	HostFaultKeyUnreadable        = "cli.host.fault.key_unreadable"
	HostFaultKeyPinMissing        = "cli.host.fault.key_pin_missing"
	HostFaultBinaryChanged        = "cli.host.fault.binary_changed"
	HostFaultDigestUnread         = "cli.host.fault.digest_unreadable"
	HostFaultHostFull             = "cli.host.fault.host_full"
	HostFaultWaitLimit            = "cli.host.fault.wait_limit"
	HostFaultProjectDenied        = "cli.host.fault.project_not_allowed"
	HostFaultProjectRole          = "cli.host.fault.project_role_too_low"
	HostFaultProjectHost          = "cli.host.fault.project_host_not_declared"
	HostFaultCallerUnlinked       = "cli.host.fault.caller_unlinked"
	HostFaultProjectMissing       = "cli.host.fault.project_missing"
	HostFaultWhenFullInvalid      = "cli.host.fault.when_full_invalid"
	HostFaultMaxInvalid           = "cli.host.fault.max_sessions_invalid"
	HostFaultKnownHostsPath       = "cli.host.fault.known_hosts_path"
	HostFaultUnreachable          = "cli.host.fault.unreachable"
	HostFaultTimedOut             = "cli.host.fault.timed_out"
	HostFaultSetConflict          = "cli.host.fault.set_conflict"
	HostFaultEphemeralNeeded      = "cli.host.fault.ephemeral_needed"
	HostFaultEphemeralInvalid     = "cli.host.fault.ephemeral_invalid"
	HostFaultCurrencyWithoutPrice = "cli.host.fault.currency_without_price"
	HostFaultPriceAmount          = "cli.host.fault.price_amount"
	HostFaultPriceCurrency        = "cli.host.fault.price_currency"
	HostFaultStartAtInvalid       = "cli.host.fault.start_at_invalid"
	HostFaultStartCommandQuote    = "cli.host.fault.start_command_quote"
	HostFaultStartNoCommand       = "cli.host.fault.start_no_command"
	HostFaultStartInProgress      = "cli.host.fault.start_in_progress"
	HostFaultAlreadyReachable     = "cli.host.fault.already_reachable"
	HostFaultStartExit            = "cli.host.fault.start_exit"
	HostFaultStartExitSilent      = "cli.host.fault.start_exit_silent"
	HostFaultStartMissing         = "cli.host.fault.start_missing"
	HostFaultStillSilent          = "cli.host.fault.still_silent"
	HostStarted                   = "cli.host.start.done"
	HostFaultSSHTargetDash        = "cli.host.fault.ssh_target_dash"
	HostFaultSetNothing           = "cli.host.fault.set_nothing"
	HostFaultKeyFormat            = "cli.host.fault.key_format"
	HostFaultProjectsEmpty        = "cli.host.fault.projects_empty"
	HostFaultProjectsRequired     = "cli.host.fault.projects_required"
	HostFaultProjectName          = "cli.host.fault.project_name"
	HostFaultUnknownHost          = "cli.host.fault.unknown_host"
	HostFaultHostReplaced         = "cli.host.fault.host_replaced"
	HostFaultHostExists           = "cli.host.fault.host_exists"
	HostFaultDigestCommand        = "cli.host.fault.digest_command"
	HostFaultLoadUnread           = "cli.host.fault.load_unreadable"
	HostFaultSSHTooOld            = "cli.host.fault.ssh_too_old"
	HostFaultSSHNoVersion         = "cli.host.fault.ssh_version_unknown"
	HostFaultRSAKeyShort          = "cli.host.fault.rsa_key_short"
	HostFaultHostKeyType          = "cli.host.fault.host_key_type"
	HostFaultTLSPartial           = "cli.host.fault.tls_partial"
	HostFaultTLSCAFile            = "cli.host.fault.tls_ca_file"
	CmdParamHostAddAllowAll       = "cli.help.param.host.add.allow_all_projects"
	CmdParamHostAddHostKey        = "cli.help.param.host.add.host_key"
	CmdParamHostAddProjects       = "cli.help.param.host.add.allow_project"
	CmdParamHostAddMax            = "cli.help.param.host.add.max_sessions"
	CmdParamHostAddWhenFull       = "cli.help.param.host.add.when_full"
	CmdParamHostTrustKey          = "cli.help.param.host.trust.host_key"
	CmdParamHostSetName           = "cli.help.param.host.set.name"
	CmdParamHostSetProjects       = "cli.help.param.host.set.allow_project"
	CmdParamHostSetAllowAll       = "cli.help.param.host.set.allow_all_projects"
	CmdParamHostSetWhenFull       = "cli.help.param.host.set.when_full"
	CmdParamHostAddEphemeral      = "cli.help.param.host.add.ephemeral"
	CmdParamHostAddHourlyPrice    = "cli.help.param.host.add.hourly_price"
	CmdParamHostAddCurrency       = "cli.help.param.host.add.currency"
	CmdParamHostAddStartAt        = "cli.help.param.host.add.start_at"
	CmdParamHostSetEphemeral      = "cli.help.param.host.set.ephemeral"
	CmdParamHostSetHourlyPrice    = "cli.help.param.host.set.hourly_price"
	CmdParamHostSetCurrency       = "cli.help.param.host.set.currency"
	CmdParamHostSetStartAt        = "cli.help.param.host.set.start_at"
	CmdParamHostAddStartCommand   = "cli.help.param.host.add.start_command"
	CmdParamHostSetStartCommand   = "cli.help.param.host.set.start_command"
	CmdParamHostStartName         = "cli.help.param.host.start.name"
)

// Parameter names of host key pinning and host load replies.
const (
	ParamPinned = "Pinned"
	ParamLoad   = "Load"
	ParamCores  = "Cores"
	ParamMemory = "Memory"
)

func hostKeyKeys() map[Key][]string {
	return map[Key][]string{
		HostKeyPresented:              {ParamHost, ParamFingerprint},
		HostKeyTrusted:                {ParamHost, ParamFingerprint},
		HostKeyChangedNotice:          {ParamHost, ParamPinned, ParamFingerprint},
		HostKeyStatePinned:            nil,
		HostKeyStateBlocked:           nil,
		HostSessionsLine:              {ParamSessions, ParamMax},
		HostSessionsUnlimited:         nil,
		HostLoadLine:                  {ParamLoad},
		HostLoadUnknown:               nil,
		HostResourcesLine:             {ParamCores, ParamMemory},
		HostResourcesUnknown:          nil,
		HostResourcesUnreadable:       {ParamHost},
		HostCheckNoProvision:          {ParamHost},
		HostCheckUnanswered:           nil,
		HostAccountsUnreadable:        nil,
		HostAccountsNoHost:            nil,
		HostCheckDrift:                {ParamVersion, ParamSource, ParamHost},
		HostCheckNoWorkspace:          nil,
		HostCheckWorkspaceMissing:     {ParamPath},
		HostCheckGitMissing:           nil,
		HostCheckWorkspaceTimeout:     nil,
		HostCheckGitTimeout:           nil,
		HostListDetail:                {ParamKey, ParamSessions, ParamLoad},
		HostSetDone:                   {ParamHost},
		HostWarnConnectorWord:         {ParamFamily},
		HostWarnConnectorReserved:     {ParamFamily},
		HostWarnConnectorTaken:        {ParamFamily},
		HostWarnConnectorFile:         {ParamFamily},
		HostWarnConnectorDir:          {ParamFamily},
		HostWarnConnectorDeclared:     {ParamFamily},
		HostWarnMCPPending:            {ParamSession},
		HostWarnRefusedConnector:      {ParamFamily},
		HostFaultKeyMismatch:          nil,
		HostFaultKeyChanged:           nil,
		HostFaultKeyUnreadable:        nil,
		HostFaultKeyPinMissing:        nil,
		HostFaultBinaryChanged:        nil,
		HostFaultDigestUnread:         nil,
		HostFaultHostFull:             nil,
		HostFaultWaitLimit:            nil,
		HostFaultProjectDenied:        nil,
		HostFaultProjectRole:          nil,
		HostFaultProjectHost:          nil,
		HostFaultCallerUnlinked:       nil,
		HostFaultProjectMissing:       nil,
		HostFaultWhenFullInvalid:      nil,
		HostFaultMaxInvalid:           nil,
		HostFaultKnownHostsPath:       nil,
		HostFaultUnreachable:          nil,
		HostFaultTimedOut:             nil,
		HostFaultSetConflict:          nil,
		HostFaultEphemeralNeeded:      nil,
		HostFaultEphemeralInvalid:     nil,
		HostFaultCurrencyWithoutPrice: nil,
		HostFaultPriceAmount:          nil,
		HostFaultPriceCurrency:        nil,
		HostFaultStartAtInvalid:       nil,
		HostFaultSSHTargetDash:        nil,
		HostFaultSetNothing:           nil,
		HostFaultKeyFormat:            nil,
		HostFaultProjectsEmpty:        nil,
		HostFaultProjectsRequired:     nil,
		HostFaultProjectName:          nil,
		HostFaultUnknownHost:          nil,
		HostFaultHostReplaced:         nil,
		HostFaultHostExists:           nil,
		HostFaultDigestCommand:        nil,
		HostFaultLoadUnread:           nil,
		HostFaultSSHTooOld:            nil,
		HostFaultSSHNoVersion:         nil,
		HostFaultRSAKeyShort:          nil,
		HostFaultHostKeyType:          nil,
		HostFaultTLSPartial:           {ParamSettings},
		HostFaultTLSCAFile:            {ParamFile},
		CmdParamHostAddAllowAll:       nil,
		CmdParamHostAddHostKey:        nil,
		CmdParamHostAddProjects:       nil,
		CmdParamHostAddMax:            nil,
		CmdParamHostAddWhenFull:       nil,
		CmdParamHostTrustKey:          nil,
		CmdParamHostSetName:           nil,
		CmdParamHostSetProjects:       nil,
		CmdParamHostSetAllowAll:       nil,
		CmdParamHostSetWhenFull:       nil,
		CmdParamHostAddEphemeral:      nil,
		CmdParamHostAddHourlyPrice:    nil,
		CmdParamHostAddCurrency:       nil,
		CmdParamHostAddStartAt:        nil,
		CmdParamHostSetEphemeral:      nil,
		CmdParamHostSetHourlyPrice:    nil,
		CmdParamHostSetCurrency:       nil,
		CmdParamHostSetStartAt:        nil,
		HostFaultStartCommandQuote:    nil,
		HostFaultStartNoCommand:       nil,
		HostFaultStartInProgress:      nil,
		HostFaultAlreadyReachable:     nil,
		HostFaultStartExit:            {ParamCode, ParamOutput},
		HostFaultStartExitSilent:      {ParamCode},
		HostFaultStartMissing:         {ParamCommand},
		HostFaultStillSilent:          nil,
		HostStarted:                   {ParamHost},
		CmdParamHostAddStartCommand:   nil,
		CmdParamHostSetStartCommand:   nil,
		CmdParamHostStartName:         nil,
	}
}
