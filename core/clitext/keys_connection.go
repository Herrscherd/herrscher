package clitext

// Keys of the connection command: its usage, its listing, and the messages of add, remove and default.
const (
	CmdHelpConnectionList           = "cli.help.cmd.connection.list"
	CmdHelpConnectionAdd            = "cli.help.cmd.connection.add"
	CmdHelpConnectionRemove         = "cli.help.cmd.connection.remove"
	CmdHelpConnectionDefault        = "cli.help.cmd.connection.default"
	CmdParamConnectionRef           = "cli.help.param.connection.ref"
	CmdParamConnectionOwner         = "cli.help.param.connection.owner"
	CmdParamConnectionDefault       = "cli.help.param.connection.default"
	CmdParamConnectionOAuth         = "cli.help.param.connection.token"
	HostConnectionAdded             = "cli.host.connection.added"
	HostConnectionDefault           = "cli.host.connection.default"
	HostConnectionRow               = "cli.host.connection.row"
	HostConnectionListEmpty         = "cli.host.connection.list_empty"
	HostConnectionNever             = "cli.host.connection.never_used"
	HostFaultConnectionOperator     = "cli.host.fault.connection_operator"
	HostFaultConnectionRefMissing   = "cli.host.fault.connection_ref_missing"
	HostFaultConnectionManaged      = "cli.host.fault.connection_managed"
	HostFaultConnectionType         = "cli.host.fault.connection_type"
	HostFaultConnectionTokenVendor  = "cli.host.fault.connection_token_vendor"
	HostFaultConnectionBlankInput   = "cli.host.fault.connection_token_empty"
	HostFaultSignInConnectorMissing = "cli.host.fault.sign_in_connector_missing"
	HostFaultSignInKindMissing      = "cli.host.fault.sign_in_kind_missing"
	HostFaultConnectionNoToken      = "cli.host.fault.connection_no_token"
	HostFaultTokenExhausted         = "cli.host.fault.token_exhausted"
	HostFaultTokenRefused           = "cli.host.fault.token_refused"
	ParamType                       = "Type"
	ParamDefault                    = "Default"
	ParamLastUsed                   = "LastUsed"
)

func connectionKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpConnectionList:           nil,
		CmdHelpConnectionAdd:            nil,
		CmdHelpConnectionRemove:         nil,
		CmdHelpConnectionDefault:        nil,
		CmdParamConnectionRef:           nil,
		CmdParamConnectionOwner:         nil,
		CmdParamConnectionDefault:       nil,
		CmdParamConnectionOAuth:         nil,
		HostConnectionAdded:             {ParamID},
		HostConnectionDefault:           {ParamID},
		HostConnectionRow:               {ParamID, ParamType, ParamOwner, ParamSource, ParamDefault, ParamLastUsed},
		HostConnectionListEmpty:         nil,
		HostConnectionNever:             nil,
		HostFaultConnectionOperator:     nil,
		HostFaultConnectionRefMissing:   nil,
		HostFaultConnectionManaged:      nil,
		HostFaultConnectionType:         nil,
		HostFaultConnectionTokenVendor:  nil,
		HostFaultConnectionBlankInput:   nil,
		HostFaultSignInConnectorMissing: nil,
		HostFaultSignInKindMissing:      nil,
		HostFaultConnectionNoToken:      nil,
		HostFaultTokenExhausted:         nil,
		HostFaultTokenRefused:           nil,
	}
}
