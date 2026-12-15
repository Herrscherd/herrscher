package clitext

// Message keys of host key pinning, session limits and host load replies.
const (
	HostKeyPresented          = "cli.host.key.presented"
	HostKeyTrusted            = "cli.host.key.trusted"
	HostKeyUnpinned           = "cli.host.key.unpinned"
	HostKeyChangedNotice      = "cli.host.key.changed"
	HostKeyStatePinned        = "cli.host.key.state_pinned"
	HostKeyStateNotPinned     = "cli.host.key.state_not_pinned"
	HostKeyStateBlocked       = "cli.host.key.state_blocked"
	HostBinaryUnrecorded      = "cli.host.binary.unrecorded"
	HostSessionsLine          = "cli.host.sessions.line"
	HostSessionsUnlimited     = "cli.host.sessions.unlimited"
	HostLoadLine              = "cli.host.load.line"
	HostLoadUnknown           = "cli.host.load.unknown"
	HostResourcesLine         = "cli.host.resources.line"
	HostResourcesUnknown      = "cli.host.resources.unknown"
	HostResourcesUnreadable   = "cli.host.resources.unreadable"
	HostCheckNoProvision      = "cli.host.check.no_provision"
	HostCheckUnanswered       = "cli.host.check.unanswered"
	HostCheckDrift            = "cli.host.check.drift"
	HostCheckNoWorkspace      = "cli.host.check.no_workspace"
	HostCheckWorkspaceMissing = "cli.host.check.workspace_missing"
	HostCheckGitMissing       = "cli.host.check.git_missing"
	HostListDetail            = "cli.host.list.detail"
	HostSetDone               = "cli.host.set.done"
	HostWarnUnpinned          = "cli.host.warn.unpinned"
	HostWarnMCPPending        = "cli.host.warn.mcp_pending"
	HostWarnRefusedConnector  = "cli.host.warn.refused_connector"
	HostWarnConnectorWord     = "cli.host.warn.connector_word"
	HostWarnConnectorReserved = "cli.host.warn.connector_reserved"
	HostWarnConnectorTaken    = "cli.host.warn.connector_taken"
	HostWarnConnectorFile     = "cli.host.warn.connector_file"
	HostWarnConnectorDir      = "cli.host.warn.connector_dir"
	HostWarnConnectorDeclared = "cli.host.warn.connector_declared"
	HostFaultKeyMismatch      = "cli.host.fault.key_mismatch"
	HostFaultKeyChanged       = "cli.host.fault.key_changed"
	HostFaultKeyUnreadable    = "cli.host.fault.key_unreadable"
	HostFaultKeyPinMissing    = "cli.host.fault.key_pin_missing"
	HostFaultBinaryChanged    = "cli.host.fault.binary_changed"
	HostFaultDigestUnread     = "cli.host.fault.digest_unreadable"
	HostFaultHostFull         = "cli.host.fault.host_full"
	HostFaultWaitLimit        = "cli.host.fault.wait_limit"
	HostFaultProjectDenied    = "cli.host.fault.project_not_allowed"
	HostFaultProjectRole      = "cli.host.fault.project_role_too_low"
	HostFaultProjectHost      = "cli.host.fault.project_host_not_declared"
	HostFaultCallerUnlinked   = "cli.host.fault.caller_unlinked"
	HostFaultProjectMissing   = "cli.host.fault.project_missing"
	HostFaultWhenFullInvalid  = "cli.host.fault.when_full_invalid"
	HostFaultMaxInvalid       = "cli.host.fault.max_sessions_invalid"
	HostFaultKnownHostsPath   = "cli.host.fault.known_hosts_path"
	HostFaultUnreachable      = "cli.host.fault.unreachable"
	HostFaultSetConflict      = "cli.host.fault.set_conflict"
	HostFaultSetNothing       = "cli.host.fault.set_nothing"
	HostFaultKeyFormat        = "cli.host.fault.key_format"
	HostFaultProjectsEmpty    = "cli.host.fault.projects_empty"
	HostFaultProjectsRequired = "cli.host.fault.projects_required"
	HostFaultProjectName      = "cli.host.fault.project_name"
	HostFaultUnknownHost      = "cli.host.fault.unknown_host"
	HostFaultHostExists       = "cli.host.fault.host_exists"
	HostFaultDigestCommand    = "cli.host.fault.digest_command"
	HostFaultLoadUnread       = "cli.host.fault.load_unreadable"
	HostFaultSSHTooOld        = "cli.host.fault.ssh_too_old"
	HostFaultSSHNoVersion     = "cli.host.fault.ssh_version_unknown"
	HostFaultRSAKeyShort      = "cli.host.fault.rsa_key_short"
	HostFaultHostKeyType      = "cli.host.fault.host_key_type"
	HostFaultPinnedECDSA      = "cli.host.fault.pinned_ecdsa"
	HostFaultAuthorityCurve   = "cli.host.fault.authority_curve"
	HostFaultTLSPartial       = "cli.host.fault.tls_partial"
	HostFaultTLSCAFile        = "cli.host.fault.tls_ca_file"
	HostProjectsUnset         = "cli.host.projects.unset"
	CmdParamHostAddAllowAll   = "cli.help.param.host.add.allow_all_projects"
	CmdHelpHostTrust          = "cli.help.cmd.host.trust"
	CmdHelpHostSet            = "cli.help.cmd.host.set"
	CmdParamHostAddHostKey    = "cli.help.param.host.add.host_key"
	CmdParamHostAddProjects   = "cli.help.param.host.add.allow_project"
	CmdParamHostAddMax        = "cli.help.param.host.add.max_sessions"
	CmdParamHostAddWhenFull   = "cli.help.param.host.add.when_full"
	CmdParamHostTrustName     = "cli.help.param.host.trust.name"
	CmdParamHostTrustKey      = "cli.help.param.host.trust.host_key"
	CmdParamHostSetName       = "cli.help.param.host.set.name"
	CmdParamHostSetProjects   = "cli.help.param.host.set.allow_project"
	CmdParamHostSetAllowAll   = "cli.help.param.host.set.allow_all_projects"
	CmdParamHostSetMax        = "cli.help.param.host.set.max_sessions"
	CmdParamHostSetWhenFull   = "cli.help.param.host.set.when_full"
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
		HostKeyPresented:          {ParamHost, ParamFingerprint},
		HostKeyTrusted:            {ParamHost, ParamFingerprint},
		HostKeyUnpinned:           {ParamHost, ParamFingerprint},
		HostKeyChangedNotice:      {ParamHost, ParamPinned, ParamFingerprint},
		HostKeyStatePinned:        nil,
		HostKeyStateNotPinned:     nil,
		HostKeyStateBlocked:       nil,
		HostBinaryUnrecorded:      {ParamHost},
		HostSessionsLine:          {ParamSessions, ParamMax},
		HostSessionsUnlimited:     nil,
		HostLoadLine:              {ParamLoad},
		HostLoadUnknown:           nil,
		HostResourcesLine:         {ParamCores, ParamMemory},
		HostResourcesUnknown:      nil,
		HostResourcesUnreadable:   {ParamHost},
		HostCheckNoProvision:      {ParamHost},
		HostCheckUnanswered:       nil,
		HostCheckDrift:            {ParamVersion, ParamSource, ParamHost},
		HostCheckNoWorkspace:      nil,
		HostCheckWorkspaceMissing: {ParamPath},
		HostCheckGitMissing:       nil,
		HostListDetail:            {ParamKey, ParamSessions, ParamLoad},
		HostSetDone:               {ParamHost},
		HostWarnUnpinned:          {ParamHost},
		HostWarnConnectorWord:     {ParamFamily},
		HostWarnConnectorReserved: {ParamFamily},
		HostWarnConnectorTaken:    {ParamFamily},
		HostWarnConnectorFile:     {ParamFamily},
		HostWarnConnectorDir:      {ParamFamily},
		HostWarnConnectorDeclared: {ParamFamily},
		HostWarnMCPPending:        {ParamSession},
		HostWarnRefusedConnector:  {ParamFamily},
		HostFaultKeyMismatch:      nil,
		HostFaultKeyChanged:       nil,
		HostFaultKeyUnreadable:    nil,
		HostFaultKeyPinMissing:    nil,
		HostFaultBinaryChanged:    nil,
		HostFaultDigestUnread:     nil,
		HostFaultHostFull:         nil,
		HostFaultWaitLimit:        nil,
		HostFaultProjectDenied:    nil,
		HostFaultProjectRole:      nil,
		HostFaultProjectHost:      nil,
		HostFaultCallerUnlinked:   nil,
		HostFaultProjectMissing:   nil,
		HostFaultWhenFullInvalid:  nil,
		HostFaultMaxInvalid:       nil,
		HostFaultKnownHostsPath:   nil,
		HostFaultUnreachable:      nil,
		HostFaultSetConflict:      nil,
		HostFaultSetNothing:       nil,
		HostFaultKeyFormat:        nil,
		HostFaultProjectsEmpty:    nil,
		HostFaultProjectsRequired: nil,
		HostFaultProjectName:      nil,
		HostFaultUnknownHost:      nil,
		HostFaultHostExists:       nil,
		HostFaultDigestCommand:    nil,
		HostFaultLoadUnread:       nil,
		HostFaultSSHTooOld:        nil,
		HostFaultSSHNoVersion:     nil,
		HostFaultRSAKeyShort:      nil,
		HostFaultHostKeyType:      nil,
		HostFaultPinnedECDSA:      nil,
		HostFaultAuthorityCurve:   nil,
		HostFaultTLSPartial:       {ParamSettings},
		HostFaultTLSCAFile:        {ParamFile},
		HostProjectsUnset:         {ParamHost},
		CmdParamHostAddAllowAll:   nil,
		CmdHelpHostTrust:          nil,
		CmdHelpHostSet:            nil,
		CmdParamHostAddHostKey:    nil,
		CmdParamHostAddProjects:   nil,
		CmdParamHostAddMax:        nil,
		CmdParamHostAddWhenFull:   nil,
		CmdParamHostTrustName:     nil,
		CmdParamHostTrustKey:      nil,
		CmdParamHostSetName:       nil,
		CmdParamHostSetProjects:   nil,
		CmdParamHostSetAllowAll:   nil,
		CmdParamHostSetMax:        nil,
		CmdParamHostSetWhenFull:   nil,
	}
}
