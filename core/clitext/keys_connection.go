package clitext

// Connection verb keys: the help of each verb, and the replies and rows they print.
const (
	CmdHelpConnectionAdd          = "cli.help.cmd.connection.add"
	CmdHelpConnectionList         = "cli.help.cmd.connection.list"
	CmdHelpConnectionRemove       = "cli.help.cmd.connection.rm"
	CmdHelpConnectionDefault      = "cli.help.cmd.connection.default"
	CmdParamConnectionRef         = "cli.help.param.connection.ref"
	CmdParamConnectionOwner       = "cli.help.param.connection.owner"
	CmdParamConnectionMark        = "cli.help.param.connection.default"
	HostConnectionAdded           = "cli.host.connection.added"
	HostConnectionRemoved         = "cli.host.connection.removed"
	HostConnectionDefault         = "cli.host.connection.default"
	HostConnectionRow             = "cli.host.connection.row"
	HostConnectionListEmpty       = "cli.host.connection.list_empty"
	HostConnectionNever           = "cli.host.connection.never_used"
	HostFaultConnectionOperator   = "cli.host.fault.connection_operator"
	HostFaultConnectionRefMissing = "cli.host.fault.connection_ref_missing"
	HostFaultConnectionRefInvalid = "cli.host.fault.connection_ref_invalid"
	HostFaultConnectionManaged    = "cli.host.fault.connection_managed"
	ParamType                     = "Type"
	ParamDefault                  = "Default"
	ParamLastUsed                 = "LastUsed"
)

func connectionKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpConnectionAdd:          nil,
		CmdHelpConnectionList:         nil,
		CmdHelpConnectionRemove:       nil,
		CmdHelpConnectionDefault:      nil,
		CmdParamConnectionRef:         nil,
		CmdParamConnectionOwner:       nil,
		CmdParamConnectionMark:        nil,
		HostConnectionAdded:           {ParamID, ParamOwner},
		HostConnectionRemoved:         {ParamID},
		HostConnectionDefault:         {ParamID},
		HostConnectionRow:             {ParamID, ParamType, ParamOwner, ParamDefault, ParamLastUsed},
		HostConnectionListEmpty:       nil,
		HostConnectionNever:           nil,
		HostFaultConnectionOperator:   nil,
		HostFaultConnectionRefMissing: nil,
		HostFaultConnectionRefInvalid: nil,
		HostFaultConnectionManaged:    nil,
	}
}
