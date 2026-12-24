package clitext

const connectCommand = "connect"

// Message keys of the connect command.
const (
	ConnectUsage           = "cli.connect.usage"
	ConnectHostInvalid     = "cli.connect.host_invalid"
	ConnectDone            = "cli.connect.done"
	ConnectFailed          = "cli.connect.failed"
	ConnectStatusLine      = "cli.connect.status.line"
	ConnectNone            = "cli.connect.status.none"
	ConnectSourceNone      = "cli.connect.status.source_none"
	ConnectAccessValid     = "cli.connect.status.access_valid"
	ConnectAccessMissing   = "cli.connect.status.access_missing"
	ConnectLoginUnknown    = "cli.connect.status.login_unknown"
	ConnectInstallLine     = "cli.connect.status.install"
	ConnectRevokeLine      = "cli.connect.status.revoke"
	ConnectLogoutDone      = "cli.connect.logout_done"
	ConnectLogoutNothing   = "cli.connect.logout_nothing"
	ConnectLogoutRevoke    = "cli.connect.logout_revoke"
	CmdParamConnectHost    = "cli.help.param.connect.host"
	CmdParamConnectFolders = "cli.help.param.connect.folders"
	ParamLogin             = "Login"
	ParamAccess            = "Access"
)

func connectKeys() map[Key][]string {
	return map[Key][]string{
		ConnectUsage:         {ParamForge},
		ConnectHostInvalid:   nil,
		ConnectDone:          {ParamHost},
		ConnectFailed:        {ParamHost},
		ConnectStatusLine:    {ParamHost, ParamName, ParamSource, ParamAccess},
		ConnectNone:          {ParamName},
		ConnectSourceNone:    nil,
		ConnectAccessValid:   nil,
		ConnectAccessMissing: nil,
		ConnectLoginUnknown:  nil,
		ConnectInstallLine:   {ParamURL},
		ConnectRevokeLine:    {ParamURL},
		ConnectLogoutDone:    {ParamHost},
		ConnectLogoutNothing: {ParamHost},
		ConnectLogoutRevoke:  {ParamURL},
		CommandHelpKey([]string{connectCommand, "status"}): nil,
		CommandHelpKey([]string{connectCommand, "login"}):  nil,
		CommandHelpKey([]string{connectCommand, "logout"}): nil,
		CmdParamConnectHost:    nil,
		CmdParamConnectFolders: nil,
	}
}
