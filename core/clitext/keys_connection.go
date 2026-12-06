package clitext

// Connection verb keys: the help of each verb, and the replies and rows they print.
const (
	CmdHelpConnectionList         = "cli.help.cmd.connection.list"
	CmdHelpConnectionRemove       = "cli.help.cmd.connection.rm"
	CmdHelpConnectionDefault      = "cli.help.cmd.connection.default"
	CmdParamConnectionRef         = "cli.help.param.connection.ref"
	HostConnectionDefault         = "cli.host.connection.default"
	HostConnectionRow             = "cli.host.connection.row"
	HostConnectionListEmpty       = "cli.host.connection.list_empty"
	HostConnectionNever           = "cli.host.connection.never_used"
	HostFaultConnectionOperator   = "cli.host.fault.connection_operator"
	HostFaultConnectionRefMissing = "cli.host.fault.connection_ref_missing"
	HostFaultConnectionManaged    = "cli.host.fault.connection_managed"
	ParamType                     = "Type"
	ParamDefault                  = "Default"
	ParamLastUsed                 = "LastUsed"
)

func connectionKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpConnectionList:         nil,
		CmdHelpConnectionRemove:       nil,
		CmdHelpConnectionDefault:      nil,
		CmdParamConnectionRef:         nil,
		HostConnectionDefault:         {ParamID},
		HostConnectionRow:             {ParamID, ParamType, ParamSource, ParamDefault, ParamLastUsed},
		HostConnectionListEmpty:       nil,
		HostConnectionNever:           nil,
		HostFaultConnectionOperator:   nil,
		HostFaultConnectionRefMissing: nil,
		HostFaultConnectionManaged:    nil,
	}
}
